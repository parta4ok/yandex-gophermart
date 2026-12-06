package cases

import (
	"context"
	"time"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

// OrderService принимает номера заказов и выдаёт список заказов пользователя.
type OrderService struct {
	storage OrderStorage
}

// NewOrderService создаёт сервис заказов. Возвращает ошибку
// entities.ErrInvalidParam, если хранилище не задано.
func NewOrderService(storage OrderStorage) (*OrderService, error) {
	if storage == nil {
		return nil, errors.Wrap(entities.ErrInvalidParam, "new order service: storage is nil")
	}

	return &OrderService{storage: storage}, nil
}

// Upload принимает номер заказа пользователя на расчёт. Возвращает ошибку
// entities.ErrInvalidOrderNumber, если номер неверен,
// entities.ErrAlreadyExists, если пользователь уже загружал этот номер, и
// entities.ErrConflict, если номер загружен другим пользователем.
func (s *OrderService) Upload(ctx context.Context, userID int64, number string) error {
	orderNumber, err := entities.NewOrderNumber(number)
	if err != nil {
		return errors.Wrap(err, "upload order")
	}

	order, err := entities.NewOrder(orderNumber, userID, time.Now())
	if err != nil {
		return errors.Wrap(err, "upload order")
	}

	if err = s.storage.AddOrder(ctx, order); err != nil {
		return errors.Wrap(err, "upload order: add order")
	}

	return nil
}

// List возвращает заказы пользователя от новых к старым.
func (s *OrderService) List(ctx context.Context, userID int64) ([]*entities.Order, error) {
	orders, err := s.storage.OrdersByUser(ctx, userID)
	if err != nil {
		return nil, errors.Wrap(err, "list orders")
	}

	return orders, nil
}
