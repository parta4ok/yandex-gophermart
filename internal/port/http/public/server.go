package public

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/internal/port"
	"github.com/parta4ok/yandex-gophermart/toolkit/config"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger"
	"github.com/parta4ok/yandex-gophermart/toolkit/middleware"
)

// maxBodySize — наибольший размер тела запроса после распаковки.
const maxBodySize = 1 << 20

// Dependencies — всё, что нужно обработчикам сервера.
type Dependencies struct {
	// Auth регистрирует пользователей и выполняет вход.
	Auth port.AuthService
	// Orders принимает номера заказов и выдаёт их список.
	Orders port.OrderService
	// Balance показывает накопительный счёт и списывает баллы.
	Balance port.BalanceService
	// Authentication защищает маршруты пользователя: пропускает только
	// аутентифицированные запросы и помещает пользователя в контекст.
	Authentication func(http.Handler) http.Handler
	// Tokens задаёт срок жизни cookie с токеном.
	Tokens config.TokenConfig
	// Cookies настраивает cookie с токеном.
	Cookies config.CookieConfig
}

// Server — публичный HTTP-сервер системы лояльности.
type Server struct {
	router       *chi.Mux
	listener     *Listener
	errors       *ErrorResponder
	log          logger.Logger
	users        middleware.Users
	dependencies Dependencies
}

// NewServer создаёт сервер с общими для всех маршрутов обработчиками:
// журналированием, восстановлением после паники, сжатием и ограничением тела.
// Возвращает ошибку, если настройки, логгер или какая-либо зависимость не
// заданы.
func NewServer(settings config.HTTPServerConfig, log logger.Logger, dependencies Dependencies) (*Server, error) {
	if settings == nil || log == nil || !dependencies.complete() {
		return nil, errors.Wrap(entities.ErrInvalidParam, "new server: dependency is nil")
	}

	server := &Server{
		router:       chi.NewRouter(),
		log:          log,
		users:        middleware.NewUsers(),
		dependencies: dependencies,
	}

	if err := server.useMiddleware(log); err != nil {
		return nil, errors.Wrap(err, "new server")
	}

	responder, err := NewErrorResponder(log)
	if err != nil {
		return nil, errors.Wrap(err, "new server")
	}

	server.errors = responder
	server.registerRoutes()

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

// registerRoutes регистрирует маршруты API.
func (s *Server) registerRoutes() {
	s.router.Method(http.MethodPost, pathRegister, http.HandlerFunc(s.register))
	s.router.Method(http.MethodPost, pathLogin, http.HandlerFunc(s.login))

	s.router.Group(func(protected chi.Router) {
		protected.Use(s.dependencies.Authentication)
		protected.Method(http.MethodPost, pathOrders, http.HandlerFunc(s.uploadOrder))
		protected.Method(http.MethodGet, pathOrders, http.HandlerFunc(s.listOrders))
		protected.Method(http.MethodGet, pathBalance, http.HandlerFunc(s.getBalance))
		protected.Method(http.MethodPost, pathWithdraw, http.HandlerFunc(s.withdraw))
		protected.Method(http.MethodGet, pathWithdrawals, http.HandlerFunc(s.listWithdrawals))
	})
}

// complete сообщает, что заданы все зависимости.
func (d Dependencies) complete() bool {
	return d.Auth != nil && d.Orders != nil && d.Balance != nil &&
		d.Authentication != nil && d.Tokens != nil && d.Cookies != nil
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
