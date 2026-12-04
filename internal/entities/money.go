package entities

import (
	"math"
	"math/big"
	"regexp"
	"strconv"

	"github.com/pkg/errors"
)

const (
	// kopecksInPoint — число сотых долей в одном балле.
	kopecksInPoint = 100
	// maxDecimalLength ограничивает длину разбираемой записи числа.
	maxDecimalLength = 64
	// maxDecimalExponent ограничивает порядок числа в экспоненциальной записи:
	// без ограничения короткая строка вроде 1e999999999 занимает всю память.
	maxDecimalExponent = 100
)

// decimalPattern описывает запись числа по правилам JSON; единственная группа
// захватывает порядок экспоненциальной записи.
var decimalPattern = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE]([+-]?[0-9]+))?$`)

// Money — неотрицательная сумма баллов лояльности с точностью до сотых. Сумма
// хранится целым числом сотых долей, поэтому вычисления не накапливают ошибок
// округления. Нулевое значение готово к использованию и означает ноль баллов.
type Money struct {
	kopecks int64
}

// NewMoney создаёт сумму из целого числа сотых долей балла. Возвращает ошибку
// ErrInvalidParam, если число отрицательно.
func NewMoney(kopecks int64) (Money, error) {
	if kopecks < 0 {
		return Money{}, errors.Wrap(ErrInvalidParam, "new money: amount is negative")
	}

	return Money{kopecks: kopecks}, nil
}

// NewMoneyFromDecimal создаёт сумму из десятичной записи числа по правилам JSON,
// например "729.98" или "1e3". Возвращает ошибку ErrInvalidParam, если запись
// неверна, число отрицательно, имеет значащие цифры дальше второго знака после
// точки или не помещается в допустимый диапазон.
func NewMoneyFromDecimal(value string) (Money, error) {
	var money Money

	kopecks, err := money.parse(value)
	if err != nil {
		return Money{}, errors.Wrap(err, "new money from decimal")
	}

	if !kopecks.IsInt() {
		return Money{}, errors.Wrap(ErrInvalidParam, "new money from decimal: more than two decimal places")
	}

	money, err = money.fromInteger(kopecks.Num())
	if err != nil {
		return Money{}, errors.Wrap(err, "new money from decimal")
	}

	return money, nil
}

// NewRoundedMoney создаёт сумму из десятичной записи числа, округляя его до
// сотых по правилу «половина от нуля». Применяется к начислениям внешней
// системы. Возвращает ошибку ErrInvalidParam, если запись неверна, число
// отрицательно или не помещается в допустимый диапазон.
func NewRoundedMoney(value string) (Money, error) {
	var money Money

	kopecks, err := money.parse(value)
	if err != nil {
		return Money{}, errors.Wrap(err, "new rounded money")
	}

	// Для неотрицательной дроби a/b округление равно (2a + b) / 2b нацело.
	doubled := new(big.Int).Lsh(kopecks.Num(), 1)
	doubled.Add(doubled, kopecks.Denom())

	rounded := doubled.Quo(doubled, new(big.Int).Lsh(kopecks.Denom(), 1))

	money, err = money.fromInteger(rounded)
	if err != nil {
		return Money{}, errors.Wrap(err, "new rounded money")
	}

	return money, nil
}

// Kopecks возвращает сумму в сотых долях балла.
func (m Money) Kopecks() int64 {
	return m.kopecks
}

// IsZero сообщает, равна ли сумма нулю.
func (m Money) IsZero() bool {
	return m.kopecks == 0
}

// Add возвращает сумму m и other. Возвращает ошибку ErrInvalidParam, если
// результат не помещается в допустимый диапазон.
func (m Money) Add(other Money) (Money, error) {
	if m.kopecks > math.MaxInt64-other.kopecks {
		return Money{}, errors.Wrap(ErrInvalidParam, "add money: overflow")
	}

	return Money{kopecks: m.kopecks + other.kopecks}, nil
}

// Sub возвращает разность m и other. Возвращает ошибку ErrInsufficientFunds,
// если other больше m.
func (m Money) Sub(other Money) (Money, error) {
	if other.kopecks > m.kopecks {
		return Money{}, errors.Wrap(ErrInsufficientFunds, "subtract money")
	}

	return Money{kopecks: m.kopecks - other.kopecks}, nil
}

// String возвращает кратчайшую десятичную запись суммы: "500", "500.5",
// "729.98".
func (m Money) String() string {
	points := strconv.FormatInt(m.kopecks/kopecksInPoint, 10)
	fraction := m.kopecks % kopecksInPoint

	switch {
	case fraction == 0:
		return points
	case fraction%10 == 0:
		return points + "." + strconv.FormatInt(fraction/10, 10)
	case fraction < 10:
		return points + ".0" + strconv.FormatInt(fraction, 10)
	default:
		return points + "." + strconv.FormatInt(fraction, 10)
	}
}

// MarshalJSON записывает сумму числом JSON.
func (m Money) MarshalJSON() ([]byte, error) {
	return []byte(m.String()), nil
}

// UnmarshalJSON читает сумму из числа JSON по правилам NewMoneyFromDecimal.
// Строки, null и другие типы отклоняются с ошибкой ErrInvalidParam.
func (m *Money) UnmarshalJSON(data []byte) error {
	money, err := NewMoneyFromDecimal(string(data))
	if err != nil {
		return errors.Wrap(err, "unmarshal money")
	}

	*m = money

	return nil
}

// parse разбирает неотрицательное десятичное число и возвращает точное значение
// в сотых долях.
func (m Money) parse(value string) (*big.Rat, error) {
	if len(value) > maxDecimalLength {
		return nil, errors.Wrap(ErrInvalidParam, "number is too long")
	}

	groups := decimalPattern.FindStringSubmatch(value)
	if groups == nil {
		return nil, errors.Wrap(ErrInvalidParam, "not a decimal number")
	}

	if exponent := groups[1]; exponent != "" {
		power, err := strconv.Atoi(exponent)
		if err != nil || power > maxDecimalExponent || power < -maxDecimalExponent {
			return nil, errors.Wrap(ErrInvalidParam, "exponent is out of range")
		}
	}

	number, ok := new(big.Rat).SetString(value)
	if !ok {
		return nil, errors.Wrap(ErrInvalidParam, "not a decimal number")
	}

	if number.Sign() < 0 {
		return nil, errors.Wrap(ErrInvalidParam, "amount is negative")
	}

	return number.Mul(number, big.NewRat(kopecksInPoint, 1)), nil
}

// fromInteger создаёт сумму из целого числа сотых долей произвольной величины.
func (m Money) fromInteger(kopecks *big.Int) (Money, error) {
	if !kopecks.IsInt64() {
		return Money{}, errors.Wrap(ErrInvalidParam, "amount is out of range")
	}

	return Money{kopecks: kopecks.Int64()}, nil
}
