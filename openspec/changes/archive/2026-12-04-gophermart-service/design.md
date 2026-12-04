# Design

## Context

Есть только `go.mod` (`github.com/parta4ok/yandex-gophermart`, Go 1.27) и пустой `cmd/gophermart/main.go`. Мотивация и границы — в `proposal.md`, поведение — в `specs/`, принятые решения и порядок задач — в `docs/roadmap.md`.

CI курса собирает `cmd/gophermart` и запускает `gophermarttest` с настоящими PostgreSQL и accrual. `go test` в CI не запускается.

## Goals / Non-Goals

**Goals:**
- согласовать каталоги, интерфейсы и схему БД до начала кода, потому что слои пишутся по очереди и стыкуются только в блоке 6;
- гарантировать корректность денег и статусов при параллельной работе;
- каждый слой тестируется unit-тестами без внешних систем.

**Non-Goals:**
- несколько экземпляров сервиса, кеширование, постраничная выдача;
- абстракции под возможности, которых нет в `specs/`.

## Структура каталогов

```
cmd/gophermart/                 main: application.New(os.Args[1:], os.Environ())
pkg/application/                сборка зависимостей, жизненный цикл
internal/entities/              сущности, value objects, ошибки (errors.go)
internal/cases/                 бизнес-сценарии, фоновая обработка (worker.go) и интерфейсы для адаптеров
internal/cases/mocks/           моки этих интерфейсов
internal/port/                  интерфейсы сервисов cases
internal/port/mocks/            моки этих интерфейсов
internal/port/http/public/      HTTP-сервер и хендлеры
internal/adapter/config/        Koanf: defaults, флаги, env
internal/adapter/storage/postgres/             хранилище
internal/adapter/accrual/       HTTP-клиент accrual
internal/adapter/security/bcrypt/              хеширование паролей
internal/adapter/security/jwt/                 выпуск и проверка токенов
pkg/migrations/postgres/        SQL-миграции и Go-файл с embed.FS
toolkit/config/                 интерфейсы конфигурации
toolkit/logger/                 порт логгера, zaplog, noop
toolkit/middleware/             logging, gzip, auth, контекст пользователя
```

Зависимости направлены к `internal/entities`. `cases` не импортирует `port` и `adapter`; сервисы `cases` реализуют интерфейсы `port` неявно. `toolkit` не импортирует `internal` и `pkg`.

Моки генерируются `mockgen` для всех интерфейсов в подкаталог `mocks` (пакет `mocks`) рядом с каталогом, где объявлен интерфейс, включая `toolkit` и `pkg/application`. Альтернатива `testdata` отклонена: такие каталоги не входят в `./...`, и моки не проверялись бы сборкой и `go vet`.

## Интерфейсы между слоями

Сигнатуры задают контракт; имена аргументов могут уточняться.

### Сущности (`internal/entities`)

| Тип | Содержимое и инварианты |
|---|---|
| `User` | `NewUser(login, passwordHash)`; идентификатор задаётся сеттером при сохранении |
| `Credentials` | логин и пароль до хеширования; проверка длин и пустоты |
| `Money` | `int64` в копейках, неотрицательное; разбор и вывод десятичной записи, сложение и вычитание с проверкой переполнения |
| `OrderNumber` | строка не более 255 цифр, проверка Луна в конструкторе. Ограничение нужно, потому что номер служит ключом индекса, а его размер ограничен; номер без ограничения длины усложнил бы схему |
| `Order` | номер, владелец, `OrderStatus`, начисление, время загрузки; `Apply(AccrualResult)` сообщает, изменился ли заказ; `SetState` восстанавливает состояние из хранилища; оба запрещают выход из окончательного статуса |
| `AccrualResult` | номер, `AccrualStatus`, начисление |
| `Balance` | `current`, `withdrawn` |
| `Withdrawal` | номер, владелец, сумма больше нуля, время |

#### Ошибки (`internal/entities/errors.go`)

Все sentinel-ошибки и тип `RateLimitError` объявляются в файле `internal/entities/errors.go`.

Отдельная ошибка заводится, только если код ведёт себя по-другому; подробности передаются текстом обёртки и попадают в лог.

| Ошибка | HTTP | Когда |
|---|---|---|
| `ErrAlreadyExists` | `200` | номер уже загружен этим пользователем |
| `ErrInvalidParam` | `400` | неверный формат запроса или значения |
| `ErrUnauthorized` | `401` | неверная пара логин и пароль, недействительный токен |
| `ErrInsufficientFunds` | `402` | недостаточно средств |
| `ErrNotFound` | `404` | объект не найден |
| `ErrConflict` | `409` | логин занят, номер загружен другим пользователем |
| `ErrInvalidOrderNumber` | `422` | неверный номер заказа, повторное списание на номер |
| тип `RateLimitError` | нет | `429` от accrual; несёт `RetryAfter()`, проверяется через `errors.As` |

Таблица перевода в статусы одна для всех хендлеров; прочие ошибки дают `500` и запись в лог. Эндпоинты задания не отвечают `404`: при входе `cases` переводит `ErrNotFound` в `ErrUnauthorized`, а ответ accrual `204` (`ErrNotFound`) обрабатывается воркером.

Альтернатива — своя ошибка на каждую ситуацию — отклонена: больше веток обработки при тех же ответах.

### Интерфейсы для адаптеров (`internal/cases`)

Объявляются там, где используются; реализуются в `internal/adapter`.

```go
type UserStorage interface {
    CreateUser(ctx context.Context, user *entities.User) error        // ErrConflict
    UserByLogin(ctx context.Context, login string) (*entities.User, error) // ErrNotFound
}

type OrderStorage interface {
    AddOrder(ctx context.Context, order *entities.Order) error // ErrAlreadyExists, ErrConflict
    OrdersByUser(ctx context.Context, userID int64) ([]*entities.Order, error)
}

type AccrualStorage interface {
    ClaimPending(ctx context.Context, limit int, delay time.Duration) ([]*entities.Order, error)
    SaveResult(ctx context.Context, order *entities.Order) error
}

type BalanceStorage interface {
    Balance(ctx context.Context, userID int64) (*entities.Balance, error)
    Withdraw(ctx context.Context, withdrawal *entities.Withdrawal) error // ErrInvalidOrderNumber, ErrInsufficientFunds
    WithdrawalsByUser(ctx context.Context, userID int64) ([]*entities.Withdrawal, error)
}

type AccrualProcessor interface { // использует worker.go
    Claim(ctx context.Context, limit int, delay time.Duration) ([]*entities.Order, error)
    Process(ctx context.Context, order *entities.Order) error
}

type AccrualClient interface {
    OrderAccrual(ctx context.Context, number entities.OrderNumber) (*entities.AccrualResult, error)
}

type PasswordHasher interface {
    Hash(ctx context.Context, password string) (string, error)
    Compare(ctx context.Context, hash, password string) error // ErrUnauthorized
}

type TokenService interface {
    Issue(ctx context.Context, userID int64) (string, error)
    Verify(ctx context.Context, token string) (int64, error) // ErrUnauthorized
}
```

### Интерфейсы сервисов (`internal/port`)

Повторяют методы сервисов `internal/cases`; их использует HTTP-сервер из `port`.

```go
type AuthService interface {
    Register(ctx context.Context, credentials entities.Credentials) (string, error)
    Login(ctx context.Context, credentials entities.Credentials) (string, error)
}

type OrderService interface {
    Upload(ctx context.Context, userID int64, number string) error
    List(ctx context.Context, userID int64) ([]*entities.Order, error)
}

type BalanceService interface {
    Balance(ctx context.Context, userID int64) (*entities.Balance, error)
    Withdraw(ctx context.Context, userID int64, number string, sum entities.Money) error
    Withdrawals(ctx context.Context, userID int64) ([]*entities.Withdrawal, error)
}
```

Интерфейсы разделяются по принципу interface segregation (SOLID): каждый компонент принимает только те методы, которые ему нужны. Одна структура PostgreSQL-хранилища реализует четыре интерфейса хранения. Альтернативы — один общий интерфейс или объединение заказов с начислениями — отклонены: сервисы видели бы лишние методы.

### Стыки с `toolkit`

`toolkit/middleware` объявляет собственный интерфейс проверки токена с тем же набором метода `Verify`, поэтому не зависит от `internal`. Там же живёт контракт «идентификатор пользователя в контексте»: он появляется в задаче 4.1, чтобы хендлеры писались и тестировались до auth. Сервер получает auth-middleware параметром конструктора; в задаче 5.2 подставляется настоящий.

## Схема базы данных

```sql
users       (id BIGINT IDENTITY PK, login TEXT UNIQUE NOT NULL,
             password_hash TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL)
balances    (user_id BIGINT PK REFERENCES users,
             current BIGINT NOT NULL CHECK (current >= 0),
             withdrawn BIGINT NOT NULL CHECK (withdrawn >= 0))
orders      (number TEXT PK, user_id BIGINT NOT NULL REFERENCES users,
             status TEXT NOT NULL CHECK (status IN ('NEW','PROCESSING','INVALID','PROCESSED')),
             accrual BIGINT CHECK (accrual >= 0),
             uploaded_at TIMESTAMPTZ NOT NULL, next_check_at TIMESTAMPTZ NOT NULL)
withdrawals (order_number TEXT PK, user_id BIGINT NOT NULL REFERENCES users,
             sum BIGINT NOT NULL CHECK (sum > 0), processed_at TIMESTAMPTZ NOT NULL)

INDEX orders (user_id, uploaded_at DESC)
INDEX orders (next_check_at) WHERE status IN ('NEW','PROCESSING')
INDEX withdrawals (user_id, processed_at DESC)
```

`next_check_at` — деталь хранения, в сущность `Order` не входит. Миграции лежат в `pkg/migrations/postgres`, встраиваются в бинарник через `embed` и добавляются по задачам 3.3, 3.4, 3.5. Альтернатива — каталог внутри адаптера — отклонена: миграции описывают схему и держатся отдельно от кода хранилища.

## Decisions

### Расположение интерфейсов
Интерфейсы адаптеров живут в `cases`, интерфейсы сервисов — в `port`, то есть каждый рядом со своим потребителем. Альтернатива «все интерфейсы в `port`» отклонена: бизнес-логика зависела бы от пакета входного слоя.

### Гексагональная архитектура со слоями изнутри наружу
Альтернативы: пакет на функцию («вертикальные срезы») раньше даёт рабочий сервис, но отклонён в пользу выбранного порядка работы; плоский пакет с SQL в хендлерах не даёт тестировать логику отдельно.

### Атомарность внутри методов хранилища
Каждая составная операция — один метод с одной транзакцией. Альтернатива «unit of work» с передачей транзакции через use cases отклонена: усложняет порты и протаскивает понятие транзакции в бизнес-логику.

### Конкурентный доступ (уровень изоляции READ COMMITTED)

| Операция | Как защищена |
|---|---|
| Регистрация | в одной транзакции `users` и строка `balances`; занятый логин ловится уникальным индексом |
| Загрузка заказа | `INSERT ... ON CONFLICT DO NOTHING`; если строка не вставлена, читается владелец. Заказы не удаляются, поэтому чтение надёжно |
| Захват на опрос | одним запросом `UPDATE ... WHERE number IN (SELECT ... FOR UPDATE SKIP LOCKED) RETURNING`: выбирает самые давно ждущие и сдвигает `next_check_at` |
| Результат accrual | транзакция: `UPDATE orders ... WHERE number = $1 AND status IN ('NEW','PROCESSING')`; баланс увеличивается, только если строка изменена и заказ `PROCESSED` |
| Списание | транзакция: `INSERT withdrawals ... ON CONFLICT DO NOTHING` (нет строки — `ErrInvalidOrderNumber`), затем `UPDATE balances ... WHERE user_id = $2 AND current >= $1` (нет строки — `ErrInsufficientFunds` и откат) |

Альтернативы: `SELECT ... FOR UPDATE` с проверкой в Go — лишний запрос и больше места для ошибки; `SERIALIZABLE` — требует повторов транзакций; мьютекс в приложении — не защищает данные в БД.

### Деньги
`Money` разбирает десятичную запись через `math/big.Rat` (включая экспоненциальную форму) и выводит самостоятельно. Вход пользователя с лишними знаками отклоняется, значение accrual округляется. Альтернативы: `float64` неточен; библиотека decimal — лишняя зависимость при хранении в копейках.

### Фоновая обработка (`internal/cases/worker.go`)

Это бизнес-логика, поэтому воркер живёт в пакете `cases` рядом с сервисами и работает с сервисом начислений через `AccrualProcessor`. `internal/port` содержит только то, что принимает сообщения извне. Альтернативы: `internal/port/worker` отклонён, так как воркер ничего извне не принимает; отдельный пакет и размещение в `pkg/application` отклонены, так как это не отдельный слой.

```
диспетчер --(раз в интервал)--> Claim --> канал --> N воркеров --> Process
                                             общий gate <-- RateLimitError
```

- Пул фиксированного размера; диспетчер не захватывает новую партию, пока канал занят.
- Gate под `sync.Mutex` хранит время окончания паузы; воркер ждёт его перед запросом, ожидание прерывается отменой контекста.
- Захваченный, но не обработанный заказ вернётся в выборку после `next_check_at`.
- `Process` вызывает accrual, применяет `Order.Apply` и `SaveResult`; `204` и ошибки не меняют заказ.
- Остановка: отмена контекста и ожидание `WaitGroup` в пределах общего срока.

Значения по умолчанию: 4 воркера, партия 32, интервал 1 с, повтор заказа через 1 с, таймаут запроса 5 с. Альтернативы: только канал от хендлера теряет задания при перезапуске; горутина на заказ не ограничивает нагрузку; `LISTEN/NOTIFY` не избавляет от опроса accrual.

### Клиент accrual
Стандартный `net/http` с таймаутом. `Retry-After` принимается в секундах или как HTTP-дата. Неизвестный статус и чужой номер — ошибка. Библиотека с повторами отклонена: повтор уже обеспечивает воркер.

### Конфигурация
Koanf: источники подключаются списком в порядке приоритета; файл станет ещё одним элементом. Дополнительные настройки:

| Настройка | Флаг / env | По умолчанию |
|---|---|---|
| адрес запуска | `-a` / `RUN_ADDRESS` | `localhost:8080` |
| срок жизни токена | `-token-ttl` / `TOKEN_TTL` | `24h` |
| `Secure` у cookie | `-cookie-secure` / `COOKIE_SECURE` | `false` |
| уровень лога | `-log-level` / `LOG_LEVEL` | `info` |

Параметры воркеров, таймауты и срок остановки (10 с) — константы по умолчанию в адаптере конфигурации без внешних настроек: потребности менять их нет.

### Аутентификация
bcrypt со стандартной стоимостью. При неизвестном логине выполняется сравнение с фиктивным хешем, чтобы время ответа не выдавало наличие логина. JWT HS256 через `golang-jwt/jwt/v5`, допустимый алгоритм задаётся явно. Остальное — в `docs/roadmap.md`.

### Жизненный цикл
`application` регистрирует компоненты `StartStopper`: сначала открывается хранилище и применяются миграции, затем параллельно стартуют HTTP-сервер и воркеры; остановка идёт в обратном порядке с общим дедлайном, чтобы пул БД закрывался последним. Ошибка любого компонента останавливает остальные.

### Паттерны
Ports and adapters; repository; value object; внедрение зависимостей через конструкторы; decorator для middleware; worker pool. Фабрики, шина событий и DI-контейнер не вводятся: для них нет потребности.

### Стратегия тестирования адаптеров PostgreSQL

Хранилище тестируется только на настоящей PostgreSQL, сразу в задачах 3.3–3.5: тег сборки `integration`, адрес из `TEST_DATABASE_URI`, база поднимается локально в Docker. Проверяются миграции, запросы, ограничения, перевод ошибок и конкурентные сценарии. Хранилище работает с `pgxpool` напрямую, отдельный интерфейс пула не нужен. Слой `cases` видит только свои интерфейсы и тестируется на моках.

Альтернативы: `pgxmock` проверяет лишь отправленный SQL, но не его корректность и блокировки; оба набора тестов дублируют друг друга; `testcontainers` — тяжёлая зависимость, когда базу можно поднять командой Docker.

Остальные адаптеры тестируются без внешних систем: клиент accrual через `httptest`.

### Прочие тесты и документация
Внешние пакеты `_test`, `testify`, моки `mockgen`. Покрытие считается с `-coverpkg=./...` без сгенерированных моков. Doc-комментарии пишутся на русском языке.

## Risks / Trade-offs

- [Тесты хранилища не входят в обычный `go test` и покрытие юнит-тестами, а CI курса их не запускает] → запускать локально в задачах хранилища; покрытие измерить в 6.3 и при нехватке 60% добавить unit-тесты.
- [Слои стыкуются только в блоке 6] → интерфейсы согласованы заранее; изменение интерфейса оформляется правкой этого документа.
- [accrual может прислать больше двух знаков, а `gophermarttest` сравнивать суммы иначе, чем округление] → проверить на прогоне в 6.2.
- [Учебный ключ подписи общеизвестен] → предупреждение при старте и в README.
- [`statictest` в CI падает независимо от кода] → локально `go vet` и `golangci-lint`.
- [Результат списания при потерянном ответе: повтор получит `422`] → принято, повторное списание исключено.

## Migration Plan

Существующих данных и развёрнутого сервиса нет. Миграции применяются при старте; откат — возврат предыдущей версии кода и ручное выполнение `down`.
