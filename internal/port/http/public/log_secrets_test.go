package public_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/internal/port/http/public"
	configmocks "github.com/parta4ok/yandex-gophermart/toolkit/config/mocks"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger/zaplog"
)

// brokenWriter не принимает тело ответа.
type brokenWriter struct {
	*httptest.ResponseRecorder
}

func (brokenWriter) Write([]byte) (int, error) {
	return 0, errors.New("connection is lost")
}

func TestServerNeverLogsQueryParameters(t *testing.T) {
	t.Parallel()

	settings := configmocks.NewMockLoggerConfig(gomock.NewController(t))
	settings.EXPECT().LogLevel().Return("debug").AnyTimes()

	output := &bytes.Buffer{}
	log, err := zaplog.NewLogger(settings, output)
	require.NoError(t, err)

	created := newFixture(t)
	gomock.InOrder(
		created.orders.EXPECT().List(gomock.Any(), testUserID).Return(nil, errors.New("database")),
		created.orders.EXPECT().List(gomock.Any(), testUserID).Return(nil, entities.ErrConflict),
	)
	created.balance.EXPECT().Balance(gomock.Any(), testUserID).Return(&entities.Balance{}, nil)

	server, err := public.NewServer(serverSettings(t, ":0"), log, created.dependencies())
	require.NoError(t, err)

	const query = "?token=query-secret"

	for _, path := range []string{ordersPath, ordersPath, "/unknown"} {
		server.Handler().ServeHTTP(httptest.NewRecorder(),
			httptest.NewRequest(http.MethodGet, path+query, http.NoBody))
	}

	server.Handler().ServeHTTP(brokenWriter{httptest.NewRecorder()},
		httptest.NewRequest(http.MethodGet, balancePath+query, http.NoBody))

	for _, message := range []string{"request failed", "request rejected", "write response", "request handled"} {
		assert.Contains(t, output.String(), message)
	}

	assert.NotContains(t, output.String(), "query-secret")
}
