package port

import (
	"context"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

//go:generate go tool mockgen -source=order.go -destination=mocks/order.go -package=mocks

// OrderService принимает номера заказов и выдаёт список заказов пользователя.
type OrderService interface {
	// Upload принимает номер заказа пользователя на расчёт. Возвращает ошибку
	// entities.ErrInvalidOrderNumber, если номер неверен,
	// entities.ErrAlreadyExists, если пользователь уже загружал этот номер, и
	// entities.ErrConflict, если номер загружен другим пользователем.
	Upload(ctx context.Context, userID int64, number string) error
	// List возвращает заказы пользователя от новых к старым.
	List(ctx context.Context, userID int64) ([]*entities.Order, error)
}
