package public_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/internal/port/http/public"
	portmocks "github.com/parta4ok/yandex-gophermart/internal/port/mocks"
	configmocks "github.com/parta4ok/yandex-gophermart/toolkit/config/mocks"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger/noop"
)

// fixture — зависимости сервера, замененные моками.
type fixture struct {
	auth    *portmocks.MockAuthService
	tokens  *configmocks.MockTokenConfig
	cookies *configmocks.MockCookieConfig
	secure  bool
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	controller := gomock.NewController(t)
	created := &fixture{
		auth:    portmocks.NewMockAuthService(controller),
		tokens:  configmocks.NewMockTokenConfig(controller),
		cookies: configmocks.NewMockCookieConfig(controller),
	}

	created.tokens.EXPECT().TokenTTL().Return(24 * time.Hour).AnyTimes()
	created.cookies.EXPECT().CookieSecure().DoAndReturn(func() bool { return created.secure }).AnyTimes()

	return created
}

func (f *fixture) dependencies() public.Dependencies {
	return public.Dependencies{Auth: f.auth, Tokens: f.tokens, Cookies: f.cookies}
}

// do выполняет запрос к серверу с зависимостями fixture.
func (f *fixture) do(t *testing.T, method, path, contentType string, body io.Reader) *httptest.ResponseRecorder {
	t.Helper()

	server, err := public.NewServer(serverSettings(t, ":0"), noop.NewLogger(), f.dependencies())
	require.NoError(t, err)

	req := httptest.NewRequest(method, path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	resp := httptest.NewRecorder()
	server.Handler().ServeHTTP(resp, req)

	return resp
}

// post выполняет POST с телом body.
func (f *fixture) post(t *testing.T, path, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()

	return f.do(t, http.MethodPost, path, contentType, strings.NewReader(body))
}
