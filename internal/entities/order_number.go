package entities

import "github.com/pkg/errors"

// MaxOrderNumberLength — наибольшее число цифр в номере заказа.
const MaxOrderNumberLength = 255

// OrderNumber — номер заказа: непустая последовательность не более
// MaxOrderNumberLength цифр, проходящая проверку алгоритмом Луна. Номер хранится
// строкой, потому что может не помещаться в целочисленный тип. Значения можно сравнивать
// оператором ==.
type OrderNumber struct {
	value string
}

// NewOrderNumber создаёт номер заказа из строки цифр. Пробелы и разделители не
// допускаются. Возвращает ошибку ErrInvalidOrderNumber, если строка пуста,
// длиннее MaxOrderNumberLength, содержит не только цифры или не проходит
// проверку алгоритмом Луна.
func NewOrderNumber(value string) (OrderNumber, error) {
	number := OrderNumber{value: value}
	if err := number.validate(); err != nil {
		return OrderNumber{}, errors.Wrap(err, "new order number")
	}

	return number, nil
}

// String возвращает цифры номера.
func (n OrderNumber) String() string {
	return n.value
}

// IsZero сообщает, что номер не задан.
func (n OrderNumber) IsZero() bool {
	return n.value == ""
}

// validate проверяет номер алгоритмом Луна: каждая вторая цифра справа
// удваивается, и сумма всех цифр должна делиться на 10.
func (n OrderNumber) validate() error {
	if n.value == "" {
		return errors.Wrap(ErrInvalidOrderNumber, "number is empty")
	}

	if len(n.value) > MaxOrderNumberLength {
		return errors.Wrap(ErrInvalidOrderNumber, "number is too long")
	}

	sum := 0
	double := false

	for i := len(n.value) - 1; i >= 0; i-- {
		if n.value[i] < '0' || n.value[i] > '9' {
			return errors.Wrap(ErrInvalidOrderNumber, "number contains a non-digit character")
		}

		digit := int(n.value[i] - '0')
		if double {
			digit *= 2
			if digit > 9 {
				digit -= 9
			}
		}

		sum = (sum + digit) % 10
		double = !double
	}

	if sum != 0 {
		return errors.Wrap(ErrInvalidOrderNumber, "checksum mismatch")
	}

	return nil
}
