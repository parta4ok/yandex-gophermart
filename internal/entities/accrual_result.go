package entities

import "github.com/pkg/errors"

// AccrualResult — ответ внешней системы accrual о расчёте по одному заказу.
type AccrualResult struct {
	number  OrderNumber
	status  AccrualStatus
	accrual Money
}

// NewAccrualResult создаёт результат расчёта по заказу. Начисление равно нулю,
// если система расчёта его не сообщила; ненулевое начисление допускается только
// в статусе AccrualStatusProcessed. Возвращает ошибку ErrInvalidParam, если
// номер не задан, статус неизвестен или начисление не соответствует статусу.
func NewAccrualResult(number OrderNumber, status AccrualStatus, accrual Money) (*AccrualResult, error) {
	if number.IsZero() {
		return nil, errors.Wrap(ErrInvalidParam, "new accrual result: order number is empty")
	}

	if _, known := status.OrderStatus(); !known {
		return nil, errors.Wrapf(ErrInvalidParam, "new accrual result: unknown status %q", status)
	}

	if status != AccrualStatusProcessed && !accrual.IsZero() {
		return nil, errors.Wrapf(ErrInvalidParam, "new accrual result: accrual in status %q", status)
	}

	return &AccrualResult{number: number, status: status, accrual: accrual}, nil
}

// Number возвращает номер заказа.
func (r *AccrualResult) Number() OrderNumber {
	return r.number
}

// Status возвращает статус расчёта.
func (r *AccrualResult) Status() AccrualStatus {
	return r.status
}

// Accrual возвращает начисленную сумму.
func (r *AccrualResult) Accrual() Money {
	return r.accrual
}
