package public

import (
	"net/http"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger"
)

// ErrorResponder переводит ошибки в ответы HTTP по единой для всех обработчиков
// таблице.
type ErrorResponder struct {
	log logger.Logger
}

// NewErrorResponder создаёт ErrorResponder. Возвращает ошибку
// entities.ErrInvalidParam, если логгер не задан.
func NewErrorResponder(log logger.Logger) (*ErrorResponder, error) {
	if log == nil {
		return nil, errors.Wrap(entities.ErrInvalidParam, "new error responder: logger is nil")
	}

	return &ErrorResponder{log: log}, nil
}

// Respond отвечает статусом, соответствующим ошибке err. Клиент получает только
// стандартный текст статуса; ошибка, не входящая в таблицу, приводит к ответу
// 500 и записывается в журнал. Для entities.ErrAlreadyExists ответ 200 пуст.
func (r *ErrorResponder) Respond(resp http.ResponseWriter, req *http.Request, err error) {
	status := r.status(err)

	switch status {
	case http.StatusOK:
		resp.WriteHeader(status)

		return
	case http.StatusInternalServerError:
		r.log.Error("request failed", "uri", req.RequestURI, "method", req.Method, "error", err.Error())
	default:
		r.log.Debug("request rejected", "uri", req.RequestURI, "status", status, "error", err.Error())
	}

	http.Error(resp, http.StatusText(status), status)
}

// status возвращает статус HTTP, соответствующий ошибке.
func (r *ErrorResponder) status(err error) int {
	table := []struct {
		target error
		status int
	}{
		{target: entities.ErrAlreadyExists, status: http.StatusOK},
		{target: entities.ErrInvalidParam, status: http.StatusBadRequest},
		{target: entities.ErrUnauthorized, status: http.StatusUnauthorized},
		{target: entities.ErrInsufficientFunds, status: http.StatusPaymentRequired},
		{target: entities.ErrNotFound, status: http.StatusNotFound},
		{target: entities.ErrConflict, status: http.StatusConflict},
		{target: entities.ErrInvalidOrderNumber, status: http.StatusUnprocessableEntity},
	}

	for _, row := range table {
		if errors.Is(err, row.target) {
			return row.status
		}
	}

	return http.StatusInternalServerError
}
