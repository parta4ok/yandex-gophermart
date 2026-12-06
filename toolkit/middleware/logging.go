package middleware

import (
	"net/http"
	"time"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/toolkit/logger"
)

// Logging записывает по одному сообщению о каждом обработанном запросе. Тела,
// заголовки и параметры запроса не записываются, поэтому переданные в них пароли
// и токены в журнал не попадают.
type Logging struct {
	log logger.Logger
}

// NewLogging создаёт обработчик журналирования запросов. Возвращает ошибку
// ErrInvalidParam, если логгер не задан.
func NewLogging(log logger.Logger) (*Logging, error) {
	if log == nil {
		return nil, errors.Wrap(ErrInvalidParam, "new logging: logger is nil")
	}

	return &Logging{log: log}, nil
}

// Handler оборачивает next журналированием: путь без параметров, метод, длительность, статус и
// размер ответа.
func (l *Logging) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		started := time.Now()
		record := &recorder{ResponseWriter: resp}

		next.ServeHTTP(record, req)

		status := record.status
		if status == 0 {
			status = http.StatusOK
		}

		l.log.Info("request handled",
			"uri", req.URL.Path,
			"method", req.Method,
			"duration", time.Since(started),
			"status", status,
			"size", record.size,
		)
	})
}
