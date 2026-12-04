package cases

import (
	"context"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

//go:generate go tool mockgen -source=balance_contracts.go -destination=mocks/balance_contracts.go -package=mocks

// BalanceStorage хранит накопительные счета и историю списаний.
type BalanceStorage interface {
	// Balance возвращает состояние счёта пользователя.
	Balance(ctx context.Context, userID int64) (*entities.Balance, error)
	// Withdraw атомарно уменьшает доступные баллы, увеличивает сумму списанных и
	// сохраняет факт списания. Счёт не становится отрицательным, в том числе при
	// одновременных вызовах. Возвращает ошибку entities.ErrInvalidOrderNumber,
	// если на этот номер уже есть списание (эта проверка выполняется первой), и
	// entities.ErrInsufficientFunds, если баллов не хватает. При ошибке ничего
	// не меняется.
	Withdraw(ctx context.Context, withdrawal *entities.Withdrawal) error
	// WithdrawalsByUser возвращает списания пользователя от новых к старым. Если
	// списаний нет, возвращает пустой список без ошибки.
	WithdrawalsByUser(ctx context.Context, userID int64) ([]*entities.Withdrawal, error)
}
