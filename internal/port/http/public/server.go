package public

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/toolkit/config"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger"
	"github.com/parta4ok/yandex-gophermart/toolkit/middleware"
)

// maxBodySize — наибольший размер тела запроса после распаковки.
const maxBodySize = 1 << 20

// Server — публичный HTTP-сервер системы лояльности.
type Server struct {
	router   *chi.Mux
	listener *Listener
	errors   *ErrorResponder
}

// NewServer создаёт сервер с общими для всех маршрутов обработчиками:
// журналированием, восстановлением после паники, сжатием и ограничением тела.
// Возвращает ошибку, если настройки или логгер не заданы.
func NewServer(settings config.HTTPServerConfig, log logger.Logger) (*Server, error) {
	if settings == nil || log == nil {
		return nil, errors.Wrap(entities.ErrInvalidParam, "new server: dependency is nil")
	}

	server := &Server{router: chi.NewRouter()}

	if err := server.useMiddleware(log); err != nil {
		return nil, errors.Wrap(err, "new server")
	}

	responder, err := NewErrorResponder(log)
	if err != nil {
		return nil, errors.Wrap(err, "new server")
	}

	server.errors = responder

	listener, err := NewListener(settings, server.router)
	if err != nil {
		return nil, errors.Wrap(err, "new server")
	}

	server.listener = listener

	return server, nil
}

// Handler возвращает обработчик всех запросов сервера.
func (s *Server) Handler() http.Handler {
	return s.router
}

// Start принимает запросы и блокируется до остановки сервера.
func (s *Server) Start(ctx context.Context) error {
	return s.listener.Start(ctx)
}

// Stop корректно останавливает сервер.
func (s *Server) Stop(ctx context.Context) error {
	return s.listener.Stop(ctx)
}

// useMiddleware подключает общие обработчики. Порядок важен: журнал видит итог
// запроса, а ограничение тела действует на уже распакованные данные.
func (s *Server) useMiddleware(log logger.Logger) error {
	logging, err := middleware.NewLogging(log)
	if err != nil {
		return errors.Wrap(err, "use middleware")
	}

	recovery, err := middleware.NewRecovery(log)
	if err != nil {
		return errors.Wrap(err, "use middleware")
	}

	compression, err := middleware.NewCompression(log)
	if err != nil {
		return errors.Wrap(err, "use middleware")
	}

	bodyLimit, err := middleware.NewBodyLimit(maxBodySize)
	if err != nil {
		return errors.Wrap(err, "use middleware")
	}

	s.router.Use(logging.Handler, recovery.Handler, compression.Handler, bodyLimit.Handler)

	return nil
}
