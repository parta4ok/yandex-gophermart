package port

import (
	"context"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

//go:generate go tool mockgen -source=balance.go -destination=mocks/balance.go -package=mocks

// BalanceService показывает накопительный счёт пользователя и списывает баллы.
type BalanceService interface {
	// Balance возвращает состояние счёта пользователя.
	Balance(ctx context.Context, userID int64) (*entities.Balance, error)
	// Withdraw списывает баллы в счёт оплаты заказа. Возвращает ошибку
	// entities.ErrInvalidOrderNumber, если номер неверен или на него уже есть
	// списание, entities.ErrInvalidParam, если сумма равна нулю, и
	// entities.ErrInsufficientFunds, если баллов не хватает.
	Withdraw(ctx context.Context, userID int64, number string, sum entities.Money) error
	// Withdrawals возвращает списания пользователя от новых к старым.
	Withdrawals(ctx context.Context, userID int64) ([]*entities.Withdrawal, error)
}
