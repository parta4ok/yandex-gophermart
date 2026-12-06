package public_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/internal/port/http/public"
	configmocks "github.com/parta4ok/yandex-gophermart/toolkit/config/mocks"
	logmocks "github.com/parta4ok/yandex-gophermart/toolkit/logger/mocks"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger/noop"
)

func serverSettings(t *testing.T, address string) *configmocks.MockHTTPServerConfig {
	t.Helper()

	config := configmocks.NewMockHTTPServerConfig(gomock.NewController(t))
	config.EXPECT().Address().Return(address).AnyTimes()

	return config
}

func freeAddress(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	address := listener.Addr().String()
	require.NoError(t, listener.Close())

	return address
}

func TestErrorResponderTable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		err    error
		status int
	}{
		{err: entities.ErrAlreadyExists, status: http.StatusOK},
		{err: entities.ErrInvalidParam, status: http.StatusBadRequest},
		{err: entities.ErrUnauthorized, status: http.StatusUnauthorized},
		{err: entities.ErrInsufficientFunds, status: http.StatusPaymentRequired},
		{err: entities.ErrNotFound, status: http.StatusNotFound},
		{err: entities.ErrConflict, status: http.StatusConflict},
		{err: entities.ErrInvalidOrderNumber, status: http.StatusUnprocessableEntity},
	}

	responder, err := public.NewErrorResponder(noop.NewLogger())
	require.NoError(t, err)

	for _, test := range tests {
		resp := httptest.NewRecorder()

		responder.Respond(resp, httptest.NewRequest(http.MethodGet, "/", http.NoBody),
			errors.Wrap(test.err, "secret detail"))

		assert.Equal(t, test.status, resp.Code, test.err.Error())
		assert.NotContains(t, resp.Body.String(), "secret detail")
	}
}

func TestErrorResponderLogsUnexpectedError(t *testing.T) {
	t.Parallel()

	log := logmocks.NewMockLogger(gomock.NewController(t))
	log.EXPECT().Error("request failed", "uri", "/path", "method", http.MethodGet,
		"error", "database: secret detail")

	responder, err := public.NewErrorResponder(log)
	require.NoError(t, err)

	resp := httptest.NewRecorder()
	responder.Respond(resp, httptest.NewRequest(http.MethodGet, "/path", http.NoBody),
		errors.Wrap(errors.New("secret detail"), "database"))

	assert.Equal(t, http.StatusInternalServerError, resp.Code)
	assert.Equal(t, "Internal Server Error\n", resp.Body.String())
}

func TestListenerFinishesStartedRequestBeforeStop(t *testing.T) {
	t.Parallel()

	address := freeAddress(t)
	entered := make(chan struct{})
	release := make(chan struct{})

	listener, err := public.NewListener(serverSettings(t, address),
		http.HandlerFunc(func(resp http.ResponseWriter, _ *http.Request) {
			close(entered)
			<-release
			_, _ = io.WriteString(resp, "done")
		}))
	require.NoError(t, err)

	started := make(chan error, 1)
	go func() { started <- listener.Start(context.Background()) }()

	require.Eventually(t, func() bool {
		connection, dialErr := net.Dial("tcp", address)

		return dialErr == nil && connection.Close() == nil
	}, 5*time.Second, 10*time.Millisecond)

	answered := make(chan string, 1)

	go func() {
		response, requestErr := http.Get("http://" + address)
		if requestErr != nil {
			answered <- requestErr.Error()

			return
		}

		body, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		answered <- string(body)
	}()

	<-entered

	stopped := make(chan error, 1)
	go func() { stopped <- listener.Stop(context.Background()) }()

	require.NoError(t, <-started)

	select {
	case <-stopped:
		t.Fatal("stopped before the started request finished")
	case <-time.After(100 * time.Millisecond):
	}

	close(release)

	require.NoError(t, <-stopped)
	assert.Equal(t, "done", <-answered)
}

func TestListenerStopHonoursDeadline(t *testing.T) {
	t.Parallel()

	address := freeAddress(t)
	entered := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	listener, err := public.NewListener(serverSettings(t, address),
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			close(entered)
			<-release
		}))
	require.NoError(t, err)

	go func() { _ = listener.Start(context.Background()) }()

	go func() {
		for range 500 {
			response, requestErr := http.Get("http://" + address)
			if requestErr == nil {
				_ = response.Body.Close()

				return
			}

			select {
			case <-entered:
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}()

	<-entered

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	require.ErrorIs(t, listener.Stop(ctx), context.DeadlineExceeded)
}

func TestServerStartAndStop(t *testing.T) {
	t.Parallel()

	server, err := public.NewServer(serverSettings(t, freeAddress(t)), noop.NewLogger(), newFixture(t).dependencies())
	require.NoError(t, err)
	require.NotNil(t, server.Handler())

	require.NoError(t, server.Stop(t.Context()))
	require.NoError(t, server.Start(t.Context()))
}

func TestServerStartFailsOnBusyAddress(t *testing.T) {
	t.Parallel()

	busy, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	t.Cleanup(func() { _ = busy.Close() })

	server, err := public.NewServer(serverSettings(t, busy.Addr().String()), noop.NewLogger(), newFixture(t).dependencies())
	require.NoError(t, err)

	require.Error(t, server.Start(t.Context()))
}

func TestConstructorsRejectNilDependencies(t *testing.T) {
	t.Parallel()

	_, err := public.NewServer(nil, noop.NewLogger(), newFixture(t).dependencies())
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = public.NewServer(serverSettings(t, ":0"), noop.NewLogger(), public.Dependencies{})
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = public.NewErrorResponder(nil)
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = public.NewListener(serverSettings(t, ":0"), nil)
	require.ErrorIs(t, err, entities.ErrInvalidParam)
}
