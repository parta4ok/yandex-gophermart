package entities

// OrderStatus — статус обработки заказа в системе лояльности.
type OrderStatus string

const (
	// OrderStatusNew — заказ загружен, но ещё не попал в обработку.
	OrderStatusNew OrderStatus = "NEW"
	// OrderStatusProcessing — вознаграждение за заказ рассчитывается.
	OrderStatusProcessing OrderStatus = "PROCESSING"
	// OrderStatusInvalid — система расчёта отказала в расчёте. Статус
	// окончательный.
	OrderStatusInvalid OrderStatus = "INVALID"
	// OrderStatusProcessed — расчёт окончен. Статус окончательный.
	OrderStatusProcessed OrderStatus = "PROCESSED"
)

// IsValid сообщает, является ли значение известным статусом заказа.
func (s OrderStatus) IsValid() bool {
	switch s {
	case OrderStatusNew, OrderStatusProcessing, OrderStatusInvalid, OrderStatusProcessed:
		return true
	default:
		return false
	}
}

// IsFinal сообщает, что статус окончательный и больше не изменится.
func (s OrderStatus) IsFinal() bool {
	return s == OrderStatusInvalid || s == OrderStatusProcessed
}

// AccrualStatus — статус расчёта начисления во внешней системе accrual.
type AccrualStatus string

const (
	// AccrualStatusRegistered — заказ зарегистрирован, но вознаграждение ещё не
	// рассчитано.
	AccrualStatusRegistered AccrualStatus = "REGISTERED"
	// AccrualStatusProcessing — расчёт начисления идёт.
	AccrualStatusProcessing AccrualStatus = "PROCESSING"
	// AccrualStatusInvalid — заказ не принят к расчёту.
	AccrualStatusInvalid AccrualStatus = "INVALID"
	// AccrualStatusProcessed — расчёт начисления окончен.
	AccrualStatusProcessed AccrualStatus = "PROCESSED"
)

// OrderStatus возвращает статус заказа, соответствующий статусу расчёта. Второе
// значение равно false, если статус расчёта неизвестен.
func (s AccrualStatus) OrderStatus() (OrderStatus, bool) {
	switch s {
	case AccrualStatusRegistered, AccrualStatusProcessing:
		return OrderStatusProcessing, true
	case AccrualStatusInvalid:
		return OrderStatusInvalid, true
	case AccrualStatusProcessed:
		return OrderStatusProcessed, true
	default:
		return "", false
	}
}
