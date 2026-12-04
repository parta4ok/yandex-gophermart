package entities

import (
	"fmt"
	"time"

	"github.com/pkg/errors"
)

// Общие ошибки сервиса. Отдельная ошибка заводится, только если вызывающий код
// ведёт себя по-другому; подробности передаются обёрткой, например
// errors.Wrap(ErrConflict, "create user: login is taken"). Проверять ошибки
// следует через errors.Is.
var (
	// ErrAlreadyExists означает, что объект уже создан тем же пользователем и
	// повторное создание не является сбоем. Соответствует статусу HTTP 200.
	ErrAlreadyExists = errors.New("already exists")
	// ErrInvalidParam означает неверный формат запроса или недопустимое
	// значение параметра. Соответствует статусу HTTP 400.
	ErrInvalidParam = errors.New("invalid parameter")
	// ErrUnauthorized означает неверную пару логин и пароль или
	// недействительный токен. Соответствует статусу HTTP 401.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrInsufficientFunds означает, что на счёте не хватает баллов для
	// списания. Соответствует статусу HTTP 402.
	ErrInsufficientFunds = errors.New("insufficient funds")
	// ErrNotFound означает, что запрошенный объект не найден. Соответствует
	// статусу HTTP 404.
	ErrNotFound = errors.New("not found")
	// ErrConflict означает, что объект занят: логин уже зарегистрирован или
	// номер заказа загружен другим пользователем. Соответствует статусу
	// HTTP 409.
	ErrConflict = errors.New("conflict")
	// ErrInvalidOrderNumber означает, что номер заказа неверен или не может
	// быть использован повторно. Соответствует статусу HTTP 422.
	ErrInvalidOrderNumber = errors.New("invalid order number")
)

// RateLimitError сообщает, что внешняя система ограничила частоту запросов.
// Ошибка не переводится в статус HTTP; проверять её следует через errors.As,
// чтобы получить длительность паузы.
type RateLimitError struct {
	retryAfter time.Duration
}

// NewRateLimitError создаёт ошибку превышения частоты запросов, после которой
// повторять запросы можно не раньше чем через retryAfter.
func NewRateLimitError(retryAfter time.Duration) *RateLimitError {
	return &RateLimitError{retryAfter: retryAfter}
}

// Error возвращает описание ошибки вместе с длительностью паузы.
func (e *RateLimitError) Error() string {
	return fmt.Sprintf("rate limit exceeded, retry after %s", e.retryAfter)
}

// RetryAfter возвращает время, в течение которого не следует отправлять новые
// запросы.
func (e *RateLimitError) RetryAfter() time.Duration {
	return e.retryAfter
}
