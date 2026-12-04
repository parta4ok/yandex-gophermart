package cases

import (
	"context"
	"time"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

// BalanceService показывает накопительный счёт пользователя и списывает баллы.
type BalanceService struct {
	storage BalanceStorage
}

// NewBalanceService создаёт сервис накопительного счёта. Возвращает ошибку
// entities.ErrInvalidParam, если хранилище не задано.
func NewBalanceService(storage BalanceStorage) (*BalanceService, error) {
	if storage == nil {
		return nil, errors.Wrap(entities.ErrInvalidParam, "new balance service: storage is nil")
	}

	return &BalanceService{storage: storage}, nil
}

// Balance возвращает состояние счёта пользователя.
func (s *BalanceService) Balance(ctx context.Context, userID int64) (*entities.Balance, error) {
	balance, err := s.storage.Balance(ctx, userID)
	if err != nil {
		return nil, errors.Wrap(err, "get balance")
	}

	return balance, nil
}

// Withdraw списывает sum баллов пользователя в счёт оплаты заказа number.
// Возвращает ошибку entities.ErrInvalidOrderNumber, если номер неверен или на
// него уже есть списание, entities.ErrInvalidParam, если сумма равна нулю, и
// entities.ErrInsufficientFunds, если баллов не хватает.
func (s *BalanceService) Withdraw(ctx context.Context, userID int64, number string, sum entities.Money) error {
	orderNumber, err := entities.NewOrderNumber(number)
	if err != nil {
		return errors.Wrap(err, "withdraw")
	}

	withdrawal, err := entities.NewWithdrawal(orderNumber, userID, sum, time.Now())
	if err != nil {
		return errors.Wrap(err, "withdraw")
	}

	if err = s.storage.Withdraw(ctx, withdrawal); err != nil {
		return errors.Wrap(err, "withdraw: save withdrawal")
	}

	return nil
}

// Withdrawals возвращает списания пользователя от новых к старым.
func (s *BalanceService) Withdrawals(ctx context.Context, userID int64) ([]*entities.Withdrawal, error) {
	withdrawals, err := s.storage.WithdrawalsByUser(ctx, userID)
	if err != nil {
		return nil, errors.Wrap(err, "list withdrawals")
	}

	return withdrawals, nil
}
