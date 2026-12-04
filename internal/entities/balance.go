package entities

// Balance — состояние накопительного счёта пользователя: доступные баллы и
// сумма баллов, списанных за всё время. Обе суммы неотрицательны по свойству
// типа Money. Нулевое значение соответствует счёту без операций.
//
// Начисления и списания изменяют счёт атомарно в хранилище, поэтому Balance
// только отражает его состояние.
type Balance struct {
	current   Money
	withdrawn Money
}

// NewBalance создаёт состояние счёта из доступной и списанной сумм.
func NewBalance(current, withdrawn Money) *Balance {
	return &Balance{current: current, withdrawn: withdrawn}
}

// Current возвращает сумму доступных баллов.
func (b *Balance) Current() Money {
	return b.current
}

// Withdrawn возвращает сумму баллов, списанных за всё время.
func (b *Balance) Withdrawn() Money {
	return b.withdrawn
}
