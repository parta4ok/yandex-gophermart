package public_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/internal/port/http/public"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger/noop"
	"github.com/parta4ok/yandex-gophermart/toolkit/middleware"
	"github.com/parta4ok/yandex-gophermart/toolkit/middleware/mocks"
)

// protectedServer возвращает обработчик сервера с настоящей проверкой токена.
func protectedServer(t *testing.T, created *fixture, verifier middleware.TokenVerifier) http.Handler {
	t.Helper()

	authentication, err := middleware.NewAuthentication(verifier, noop.NewLogger())
	require.NoError(t, err)

	dependencies := created.dependencies()
	dependencies.Authentication = authentication.Handler

	server, err := public.NewServer(serverSettings(t, ":0"), noop.NewLogger(), dependencies)
	require.NoError(t, err)

	return server.Handler()
}

func TestProtectedRoutesRequireToken(t *testing.T) {
	t.Parallel()

	handler := protectedServer(t, newFixture(t), mocks.NewMockTokenVerifier(gomock.NewController(t)))

	routes := []struct {
		method string
		path   string
	}{
		{method: http.MethodPost, path: ordersPath},
		{method: http.MethodGet, path: ordersPath},
		{method: http.MethodGet, path: balancePath},
		{method: http.MethodPost, path: withdrawPath},
		{method: http.MethodGet, path: withdrawalsPath},
	}

	for _, route := range routes {
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, httptest.NewRequest(route.method, route.path, http.NoBody))

		assert.Equal(t, http.StatusUnauthorized, resp.Code, route.method+" "+route.path)
	}
}

func TestProtectedRouteReceivesTokenOwner(t *testing.T) {
	t.Parallel()

	created := newFixture(t)
	verifier := mocks.NewMockTokenVerifier(gomock.NewController(t))
	verifier.EXPECT().Verify(gomock.Any(), "good").Return(testUserID, nil)
	created.orders.EXPECT().List(gomock.Any(), testUserID).Return(nil, nil)

	req := httptest.NewRequest(http.MethodGet, ordersPath, http.NoBody)
	req.Header.Set("Authorization", "Bearer good")

	resp := httptest.NewRecorder()
	protectedServer(t, created, verifier).ServeHTTP(resp, req)

	assert.Equal(t, http.StatusNoContent, resp.Code)
}

func TestRegistrationAndLoginAreOpen(t *testing.T) {
	t.Parallel()

	created := newFixture(t)
	created.expect(registerPath, "", entities.ErrConflict)
	created.expect(loginPath, "", entities.ErrUnauthorized)

	handler := protectedServer(t, created, mocks.NewMockTokenVerifier(gomock.NewController(t)))

	for path, status := range map[string]int{registerPath: http.StatusConflict, loginPath: http.StatusUnauthorized} {
		resp := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(validBody))
		req.Header.Set("Content-Type", jsonType)
		handler.ServeHTTP(resp, req)

		assert.Equal(t, status, resp.Code, path)
	}
}
