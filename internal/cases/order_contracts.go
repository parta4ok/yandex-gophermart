package cases

import (
	"context"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

//go:generate go tool mockgen -source=order_contracts.go -destination=mocks/order_contracts.go -package=mocks

// OrderStorage хранит заказы пользователей.
type OrderStorage interface {
	// AddOrder сохраняет новый заказ. Номер заказа принадлежит не более чем
	// одному пользователю, в том числе при одновременных вызовах. Возвращает
	// ошибку entities.ErrAlreadyExists, если номер уже загружен этим же
	// пользователем, и entities.ErrConflict, если другим.
	AddOrder(ctx context.Context, order *entities.Order) error
	// OrdersByUser возвращает заказы пользователя от новых к старым. Если
	// заказов нет, возвращает пустой список без ошибки.
	OrdersByUser(ctx context.Context, userID int64) ([]*entities.Order, error)
}
