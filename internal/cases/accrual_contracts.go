package cases

import (
	"context"
	"time"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

//go:generate go tool mockgen -source=accrual_contracts.go -destination=mocks/accrual_contracts.go -package=mocks

// AccrualStorage выдаёт незавершённые заказы на опрос и сохраняет результаты.
type AccrualStorage interface {
	// ClaimPending возвращает не больше limit незавершённых заказов, дольше всех
	// ждущих опроса, и закрепляет их за вызывающим на время lease: до его
	// истечения или вызова Postpone заказ повторно не выдаётся. Одновременные
	// вызовы не получают один и тот же заказ.
	ClaimPending(ctx context.Context, limit int, lease time.Duration) ([]*entities.Order, error)
	// Postpone заменяет срок следующей выдачи незавершённого заказа: он будет
	// выдан не раньше чем через delay. Завершённый заказ не меняется.
	Postpone(ctx context.Context, number entities.OrderNumber, delay time.Duration) error
	// SaveResult сохраняет статус и начисление заказа и, если заказ обработан,
	// увеличивает счёт владельца. Операция атомарна. Заказ, уже имеющий в
	// хранилище окончательный статус, не меняется и повторно не начисляется;
	// ошибкой это не является.
	SaveResult(ctx context.Context, order *entities.Order) error
}

// AccrualClient получает сведения о расчёте из внешней системы accrual.
type AccrualClient interface {
	// OrderAccrual возвращает результат расчёта по номеру заказа. Возвращает
	// ошибку entities.ErrNotFound, если заказ не зарегистрирован в системе
	// расчёта, и *entities.RateLimitError, если превышена частота запросов.
	OrderAccrual(ctx context.Context, number entities.OrderNumber) (*entities.AccrualResult, error)
}

// AccrualProcessor обрабатывает незавершённые заказы. Используется фоновым
// обработчиком.
type AccrualProcessor interface {
	// Claim возвращает не больше limit заказов на обработку и закрепляет их за
	// вызывающим на время lease.
	Claim(ctx context.Context, limit int, lease time.Duration) ([]*entities.Order, error)
	// Process запрашивает расчёт по заказу и сохраняет изменения.
	Process(ctx context.Context, order *entities.Order) error
	// Postpone освобождает заказ, назначая следующую обработку не раньше чем
	// через delay.
	Postpone(ctx context.Context, order *entities.Order, delay time.Duration) error
}
