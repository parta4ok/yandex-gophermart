package public

import (
	"context"
	stderrors "errors"
	"net/http"
	"time"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/toolkit/config"
)

// Ограничения времени соединения, защищающие сервер от медленных клиентов.
const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = time.Minute
)

// Listener принимает соединения и передаёт запросы обработчику.
type Listener struct {
	server *http.Server
}

// NewListener создаёт Listener. Возвращает ошибку entities.ErrInvalidParam, если
// настройки или обработчик не заданы.
func NewListener(settings config.HTTPServerConfig, handler http.Handler) (*Listener, error) {
	if settings == nil || handler == nil {
		return nil, errors.Wrap(entities.ErrInvalidParam, "new listener: dependency is nil")
	}

	return &Listener{server: &http.Server{
		Addr:              settings.Address(),
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}}, nil
}

// Start принимает запросы и блокируется до остановки методом Stop, после которой
// возвращает nil. Другую ошибку возвращает, если принимать запросы невозможно.
func (l *Listener) Start(context.Context) error {
	err := l.server.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return errors.Wrap(err, "start http server")
	}

	return nil
}

// Stop прекращает приём новых запросов и дожидается завершения начатых, пока не
// отменён ctx; после этого оставшиеся соединения разрываются.
func (l *Listener) Stop(ctx context.Context) error {
	if err := l.server.Shutdown(ctx); err != nil {
		return errors.Wrap(stderrors.Join(err, l.server.Close()), "stop http server")
	}

	return nil
}
