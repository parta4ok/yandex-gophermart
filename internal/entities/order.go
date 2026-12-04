package entities

import (
	"time"

	"github.com/pkg/errors"
)

// Order — номер заказа, переданный пользователем на расчёт баллов лояльности.
// Заказ в окончательном статусе не изменяется, а начисление бывает только у
// обработанного заказа.
type Order struct {
	number     OrderNumber
	userID     int64
	status     OrderStatus
	accrual    Money
	uploadedAt time.Time
}

// NewOrder создаёт заказ пользователя в статусе OrderStatusNew без начисления.
// Возвращает ошибку ErrInvalidParam, если номер или время загрузки не заданы
// либо идентификатор пользователя не положителен.
func NewOrder(number OrderNumber, userID int64, uploadedAt time.Time) (*Order, error) {
	if number.IsZero() {
		return nil, errors.Wrap(ErrInvalidParam, "new order: order number is empty")
	}

	if userID <= 0 {
		return nil, errors.Wrap(ErrInvalidParam, "new order: user id is not positive")
	}

	if uploadedAt.IsZero() {
		return nil, errors.Wrap(ErrInvalidParam, "new order: upload time is empty")
	}

	return &Order{number: number, userID: userID, status: OrderStatusNew, uploadedAt: uploadedAt}, nil
}

// SetState задаёт статус и начисление, например при восстановлении заказа из
// хранилища. Возвращает ошибку ErrConflict, если заказ уже в окончательном
// статусе, и ErrInvalidParam, если статус неизвестен или начисление задано не
// для обработанного заказа.
func (o *Order) SetState(status OrderStatus, accrual Money) error {
	if o.status.IsFinal() {
		return errors.Wrapf(ErrConflict, "set order state: status %q is final", o.status)
	}

	if !status.IsValid() {
		return errors.Wrapf(ErrInvalidParam, "set order state: unknown status %q", status)
	}

	if status != OrderStatusProcessed && !accrual.IsZero() {
		return errors.Wrapf(ErrInvalidParam, "set order state: accrual in status %q", status)
	}

	o.status = status
	o.accrual = accrual

	return nil
}

// Apply применяет к заказу результат расчёта и сообщает, изменился ли заказ.
// Возвращает ошибку ErrInvalidParam, если результат не задан или относится к
// другому заказу, и ErrConflict, если заказ уже в окончательном статусе.
func (o *Order) Apply(result *AccrualResult) (bool, error) {
	if result == nil {
		return false, errors.Wrap(ErrInvalidParam, "apply accrual result: result is nil")
	}

	if result.Number() != o.number {
		return false, errors.Wrap(ErrInvalidParam, "apply accrual result: order number mismatch")
	}

	status, known := result.Status().OrderStatus()
	if !known {
		return false, errors.Wrap(ErrInvalidParam, "apply accrual result: unknown status")
	}

	previous := o.status
	if err := o.SetState(status, result.Accrual()); err != nil {
		return false, errors.Wrap(err, "apply accrual result")
	}

	return previous != status, nil
}

// Number возвращает номер заказа.
func (o *Order) Number() OrderNumber {
	return o.number
}

// UserID возвращает идентификатор владельца заказа.
func (o *Order) UserID() int64 {
	return o.userID
}

// Status возвращает статус обработки заказа.
func (o *Order) Status() OrderStatus {
	return o.status
}

// Accrual возвращает начисление за заказ; ноль означает, что начисления нет.
func (o *Order) Accrual() Money {
	return o.accrual
}

// UploadedAt возвращает время загрузки номера заказа.
func (o *Order) UploadedAt() time.Time {
	return o.uploadedAt
}
