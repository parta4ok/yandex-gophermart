package middleware_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	configmocks "github.com/parta4ok/yandex-gophermart/toolkit/config/mocks"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger/zaplog"
	"github.com/parta4ok/yandex-gophermart/toolkit/middleware"
	"github.com/parta4ok/yandex-gophermart/toolkit/middleware/mocks"
)

func TestQueryParametersAreNotLogged(t *testing.T) {
	t.Parallel()

	controller := gomock.NewController(t)
	settings := configmocks.NewMockLoggerConfig(controller)
	settings.EXPECT().LogLevel().Return("debug").AnyTimes()

	output := &bytes.Buffer{}
	log, err := zaplog.NewLogger(settings, output)
	require.NoError(t, err)

	verifier := mocks.NewMockTokenVerifier(controller)
	verifier.EXPECT().Verify(gomock.Any(), "bad").Return(int64(0), errors.New("invalid"))

	logging, err := middleware.NewLogging(log)
	require.NoError(t, err)

	authentication, err := middleware.NewAuthentication(verifier, log)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/api/user/orders?token=query-secret&password=query-password",
		http.NoBody)
	req.Header.Set("Authorization", "Bearer bad")

	resp := serve(logging.Handler(authentication.Handler(http.HandlerFunc(echo))), req)

	require.Equal(t, http.StatusUnauthorized, resp.Code)
	assert.Contains(t, output.String(), `"uri":"/api/user/orders"`)
	assert.Contains(t, output.String(), "request is not authenticated")
	assert.NotContains(t, output.String(), "query-secret")
	assert.NotContains(t, output.String(), "query-password")
}
