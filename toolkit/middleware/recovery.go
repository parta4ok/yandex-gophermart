package middleware

import (
	"net/http"
	"runtime/debug"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/toolkit/logger"
)

// Recovery превращает панику обработчика в ответ 500 и записывает её в журнал.
type Recovery struct {
	log logger.Logger
}

// NewRecovery создаёт обработчик восстановления после паники. Возвращает ошибку
// ErrInvalidParam, если логгер не задан.
func NewRecovery(log logger.Logger) (*Recovery, error) {
	if log == nil {
		return nil, errors.Wrap(ErrInvalidParam, "new recovery: logger is nil")
	}

	return &Recovery{log: log}, nil
}

// Handler оборачивает next восстановлением после паники. Паника
// http.ErrAbortHandler передаётся дальше, как ожидает net/http.
func (r *Recovery) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		defer func() {
			reason := recover()
			if reason == nil {
				return
			}

			if reason == http.ErrAbortHandler {
				panic(reason)
			}

			r.log.Error("handler panicked", "panic", reason, "stack", string(debug.Stack()))
			http.Error(resp, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		}()

		next.ServeHTTP(resp, req)
	})
}
