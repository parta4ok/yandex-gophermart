package application

import (
	"context"
	"io"
	"os"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/adapter/accrual"
	"github.com/parta4ok/yandex-gophermart/internal/adapter/config"
	"github.com/parta4ok/yandex-gophermart/internal/adapter/security/bcrypt"
	"github.com/parta4ok/yandex-gophermart/internal/adapter/security/jwt"
	"github.com/parta4ok/yandex-gophermart/internal/adapter/storage/postgres"
	"github.com/parta4ok/yandex-gophermart/internal/cases"
	"github.com/parta4ok/yandex-gophermart/internal/port/http/public"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger/zaplog"
	"github.com/parta4ok/yandex-gophermart/toolkit/middleware"
)

// Option изменяет сборку приложения.
type Option func(*options)

// options — параметры сборки приложения.
type options struct {
	logOutput io.Writer
}

// WithLogOutput направляет журнал в output вместо стандартного вывода.
func WithLogOutput(output io.Writer) Option {
	return func(settings *options) { settings.logOutput = output }
}

// Application — собранный сервис «Гофермарт».
type Application struct {
	supervisor *Supervisor
}

// New собирает приложение по аргументам командной строки args (без имени
// программы) и переменным окружения environ. Соединения не открываются до вызова
// Run. Возвращает ошибку, если настройки неверны.
func New(args, environ []string, opts ...Option) (*Application, error) {
	assembly := options{logOutput: os.Stdout}
	for _, apply := range opts {
		apply(&assembly)
	}

	settings, err := config.NewConfig(args, environ)
	if err != nil {
		return nil, errors.Wrap(err, "new application")
	}

	log, err := zaplog.NewLogger(settings, assembly.logOutput)
	if err != nil {
		return nil, errors.Wrap(err, "new application")
	}

	if settings.SigningKeyIsPublic() {
		log.Warn("tokens are signed with the public training key, set JWT_SECRET to protect them")
	}

	application := &Application{}
	if err = application.assemble(settings, log); err != nil {
		return nil, errors.Wrap(err, "new application")
	}

	return application, nil
}

// Run выполняет приложение до отмены ctx или сбоя одного из компонентов и
// корректно останавливает его.
func (a *Application) Run(ctx context.Context) error {
	if err := a.supervisor.Run(ctx); err != nil {
		return errors.Wrap(err, "run application")
	}

	return nil
}

// assemble создаёт компоненты приложения и связывает их.
func (a *Application) assemble(settings *config.Config, log logger.Logger) error {
	storage, err := postgres.NewStorage(settings, log)
	if err != nil {
		return errors.Wrap(err, "assemble")
	}

	dependencies, err := a.services(settings, log, storage)
	if err != nil {
		return errors.Wrap(err, "assemble")
	}

	server, err := public.NewServer(settings, log, dependencies)
	if err != nil {
		return errors.Wrap(err, "assemble")
	}

	worker, err := a.worker(settings, log, storage)
	if err != nil {
		return errors.Wrap(err, "assemble")
	}

	a.supervisor, err = NewSupervisor(
		[]StartStopper{storage}, []StartStopper{server, worker}, settings.ShutdownTimeout(), log)
	if err != nil {
		return errors.Wrap(err, "assemble")
	}

	return nil
}

// services создаёт сценарии и обработчики, нужные HTTP-серверу.
func (a *Application) services(
	settings *config.Config,
	log logger.Logger,
	storage *postgres.Storage,
) (public.Dependencies, error) {
	tokens, err := jwt.NewTokenService(settings)
	if err != nil {
		return public.Dependencies{}, errors.Wrap(err, "services")
	}

	auth, err := cases.NewAuthService(context.Background(), storage, bcrypt.NewHasher(), tokens)
	if err != nil {
		return public.Dependencies{}, errors.Wrap(err, "services")
	}

	orders, err := cases.NewOrderService(storage)
	if err != nil {
		return public.Dependencies{}, errors.Wrap(err, "services")
	}

	balance, err := cases.NewBalanceService(storage)
	if err != nil {
		return public.Dependencies{}, errors.Wrap(err, "services")
	}

	authentication, err := middleware.NewAuthentication(tokens, log)
	if err != nil {
		return public.Dependencies{}, errors.Wrap(err, "services")
	}

	return public.Dependencies{
		Auth:           auth,
		Orders:         orders,
		Balance:        balance,
		Authentication: authentication.Handler,
		Tokens:         settings,
		Cookies:        settings,
	}, nil
}

// worker создаёт фоновый обработчик начислений.
func (a *Application) worker(
	settings *config.Config,
	log logger.Logger,
	storage *postgres.Storage,
) (*cases.Worker, error) {
	client, err := accrual.NewClient(settings)
	if err != nil {
		return nil, errors.Wrap(err, "worker")
	}

	processor, err := cases.NewAccrualService(storage, client)
	if err != nil {
		return nil, errors.Wrap(err, "worker")
	}

	worker, err := cases.NewWorker(processor, settings, log)
	if err != nil {
		return nil, errors.Wrap(err, "worker")
	}

	return worker, nil
}
