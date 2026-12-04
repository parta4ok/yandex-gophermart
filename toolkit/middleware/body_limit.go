package middleware

import (
	"net/http"

	"github.com/pkg/errors"
)

// BodyLimit ограничивает размер тела запроса. Чтение сверх ограничения
// завершается ошибкой *http.MaxBytesError.
type BodyLimit struct {
	limit int64
}

// NewBodyLimit создаёт ограничение тела в limit байт. Возвращает ошибку
// ErrInvalidParam, если ограничение не положительно.
func NewBodyLimit(limit int64) (*BodyLimit, error) {
	if limit <= 0 {
		return nil, errors.Wrap(ErrInvalidParam, "new body limit: limit is not positive")
	}

	return &BodyLimit{limit: limit}, nil
}

// Handler оборачивает next ограничением тела запроса. Чтобы ограничивать размер
// распакованного тела, обработчик ставится после Compression.
func (l *BodyLimit) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		req.Body = http.MaxBytesReader(resp, req.Body, l.limit)

		next.ServeHTTP(resp, req)
	})
}
