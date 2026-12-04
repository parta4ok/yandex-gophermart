package cases

import (
	"context"
	"time"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

// AccrualService доводит заказы до окончательного статуса по данным внешней
// системы расчёта начислений.
type AccrualService struct {
	storage AccrualStorage
	client  AccrualClient
}

// NewAccrualService создаёт сервис обработки начислений. Возвращает ошибку
// entities.ErrInvalidParam, если какая-либо зависимость не задана.
func NewAccrualService(storage AccrualStorage, client AccrualClient) (*AccrualService, error) {
	if storage == nil || client == nil {
		return nil, errors.Wrap(entities.ErrInvalidParam, "new accrual service: dependency is nil")
	}

	return &AccrualService{storage: storage, client: client}, nil
}

// Claim возвращает не больше limit незавершённых заказов и откладывает их
// повторную выдачу на delay. Возвращает ошибку entities.ErrInvalidParam, если
// limit или delay не положительны.
func (s *AccrualService) Claim(ctx context.Context, limit int, delay time.Duration) ([]*entities.Order, error) {
	if limit <= 0 || delay <= 0 {
		return nil, errors.Wrap(entities.ErrInvalidParam, "claim orders: limit and delay must be positive")
	}

	orders, err := s.storage.ClaimPending(ctx, limit, delay)
	if err != nil {
		return nil, errors.Wrap(err, "claim orders")
	}

	return orders, nil
}

// Process запрашивает расчёт по заказу, применяет результат и сохраняет заказ,
// если он изменился. При любой ошибке системы расчёта заказ не сохраняется:
// entities.ErrNotFound означает, что система расчёта ещё не знает заказ, а
// *entities.RateLimitError — что запросы нужно приостановить.
func (s *AccrualService) Process(ctx context.Context, order *entities.Order) error {
	if order == nil {
		return errors.Wrap(entities.ErrInvalidParam, "process order: order is nil")
	}

	result, err := s.client.OrderAccrual(ctx, order.Number())
	if err != nil {
		return errors.Wrap(err, "process order: request accrual")
	}

	changed, err := order.Apply(result)
	if err != nil {
		return errors.Wrap(err, "process order")
	}

	if !changed {
		return nil
	}

	if err = s.storage.SaveResult(ctx, order); err != nil {
		return errors.Wrap(err, "process order: save result")
	}

	return nil
}
