# Гофермарт

Накопительная система лояльности: дипломный проект курса «Go-разработчик»
Яндекс Практикума. Задание — в [`SPECIFICATION.md`](SPECIFICATION.md) и
[`docs/requirements.md`](docs/requirements.md).

Пользователь регистрируется, передаёт номера заказов, получает за них баллы из
внешней системы расчёта (accrual) и тратит баллы на новые заказы.

## Запуск

Нужны Go (версия из `go.mod`), PostgreSQL и система расчёта из `cmd/accrual`.
Пример для macOS на Apple Silicon с тестовой базой из Docker:

```sh
docker compose -f docker-compose.test.yml up -d --wait

./cmd/accrual/accrual_darwin_arm64 -a localhost:8081 \
  -d 'postgres://postgres:postgres@localhost:55432/postgres?sslmode=disable'
```

В другом терминале:

```sh
go run ./cmd/gophermart -a localhost:8080 -r localhost:8081 \
  -d 'postgres://postgres:postgres@localhost:55432/postgres?sslmode=disable'
```

Схема базы создаётся и обновляется при старте. Сервис останавливается по
`SIGINT` и `SIGTERM`, дожидаясь начатых запросов.

## Настройки

Переменная окружения важнее флага, флаг важнее значения по умолчанию. Неверное
значение приводит к ошибке запуска.

| Флаг | Переменная | По умолчанию | Назначение |
| --- | --- | --- | --- |
| `-a` | `RUN_ADDRESS` | `localhost:8080` | адрес и порт сервиса |
| `-d` | `DATABASE_URI` | обязательна | подключение к PostgreSQL |
| `-r` | `ACCRUAL_SYSTEM_ADDRESS` | обязательна | адрес системы расчёта |
| `-s` | `JWT_SECRET` | учебный ключ | ключ подписи токенов, не короче 32 байт |
| `-token-ttl` | `TOKEN_TTL` | `24h` | срок жизни токена |
| `-cookie-secure` | `COOKIE_SECURE` | `false` | передавать cookie только по HTTPS |
| `-log-level` | `LOG_LEVEL` | `info` | `debug`, `info`, `warn` или `error` |

### Ключ подписи токенов

> **Внимание.** Ключ по умолчанию — учебная константа, опубликованная вместе с
> кодом. Зная её, любой может подписать токен от имени любого пользователя,
> увидеть его заказы и списать баллы. Используйте её только для обучения и
> тестов.

Для любого другого запуска задайте свой случайный ключ, лучше переменной
окружения: значения флагов видны в списке процессов.

```sh
export JWT_SECRET="$(openssl rand -hex 32)"
```

То же можно сделать флагом `-s`. При запуске с учебным ключом в журнал пишется
предупреждение; сам ключ в журнал не попадает.

## API

Описание запросов и ответов — в [`SPECIFICATION.md`](SPECIFICATION.md).

После регистрации и входа токен возвращается в заголовке
`Authorization: Bearer <token>` и в cookie `token`. Принимается любой из двух
способов; если заголовок `Authorization` присутствует, cookie не проверяется.

Поведение там, где задание его не определяет:

- номер заказа — не длиннее 255 цифр;
- повторное списание на тот же номер отклоняется с `422`;
- неверный формат запроса списания, в том числе сумма не больше нуля или с
  тремя знаками после точки, — `400`;
- тело запроса — не больше 1 МиБ.

## Тесты

Юнит-тесты не требуют внешних систем:

```sh
go test ./...
```

Интеграционные тесты используют настоящую PostgreSQL, а сквозной тест — ещё и
accrual из `cmd/accrual`:

```sh
docker compose -f docker-compose.test.yml up -d --wait

TEST_DATABASE_URI='postgres://postgres:postgres@localhost:55432/postgres?sslmode=disable' \
  go test -race -tags=integration ./...
```

Покрытие юнит-тестами без сгенерированных моков:

```sh
go test -coverpkg=./... -coverprofile=cover.out ./...
grep -v '/mocks/' cover.out > cover.nomocks.out
go tool cover -func=cover.nomocks.out | tail -1
```

Статические проверки и генерация моков:

```sh
go vet ./...
golangci-lint run --build-tags integration
go generate ./...
```

## Устройство

```
cmd/gophermart             точка входа
pkg/application            сборка и жизненный цикл
pkg/migrations/postgres    SQL-миграции, встроенные в бинарный файл
internal/entities          предметная область и ошибки
internal/cases             сценарии, фоновая обработка и интерфейсы адаптеров
internal/port              интерфейсы сценариев и HTTP API
internal/adapter           конфигурация, PostgreSQL, accrual, bcrypt, JWT
toolkit                    независимые от сервиса конфигурация, журнал, middleware
```

Решения и их обоснования — в [`docs/roadmap.md`](docs/roadmap.md) и в
спецификациях `openspec/`.

## Обновление шаблона

```sh
git remote add -m master template https://github.com/yandex-praktikum/go-musthave-diploma-tpl.git
git fetch template && git checkout template/master .github
```
