package entities

import (
	"time"

	"github.com/pkg/errors"
)

// Withdrawal — факт списания баллов в счёт оплаты нового заказа.
type Withdrawal struct {
	number      OrderNumber
	userID      int64
	sum         Money
	processedAt time.Time
}

// NewWithdrawal создаёт списание суммы sum пользователя в счёт заказа number.
// Возвращает ошибку ErrInvalidParam, если номер или время списания не заданы,
// идентификатор пользователя не положителен или сумма равна нулю.
func NewWithdrawal(number OrderNumber, userID int64, sum Money, processedAt time.Time) (*Withdrawal, error) {
	if number.IsZero() {
		return nil, errors.Wrap(ErrInvalidParam, "new withdrawal: order number is empty")
	}

	if userID <= 0 {
		return nil, errors.Wrap(ErrInvalidParam, "new withdrawal: user id is not positive")
	}

	if sum.IsZero() {
		return nil, errors.Wrap(ErrInvalidParam, "new withdrawal: sum is zero")
	}

	if processedAt.IsZero() {
		return nil, errors.Wrap(ErrInvalidParam, "new withdrawal: processing time is empty")
	}

	return &Withdrawal{number: number, userID: userID, sum: sum, processedAt: processedAt}, nil
}

// Number возвращает номер заказа, в счёт оплаты которого списаны баллы.
func (w *Withdrawal) Number() OrderNumber {
	return w.number
}

// UserID возвращает идентификатор пользователя, у которого списаны баллы.
func (w *Withdrawal) UserID() int64 {
	return w.userID
}

// Sum возвращает списанную сумму.
func (w *Withdrawal) Sum() Money {
	return w.sum
}

// ProcessedAt возвращает время списания.
func (w *Withdrawal) ProcessedAt() time.Time {
	return w.processedAt
}
