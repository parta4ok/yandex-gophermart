package public_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

const (
	registerPath = "/api/user/register"
	loginPath    = "/api/user/login"
	validBody    = `{"login":"user","password":"secret"}`
	jsonType     = "application/json"
)

// expect настраивает вызов сервиса, соответствующий пути.
func (f *fixture) expect(path, token string, err error) {
	check := func(_ context.Context, credentials entities.Credentials) (string, error) {
		if credentials.Login() != "user" || credentials.Password() != "secret" {
			return "", errors.New("unexpected credentials")
		}

		return token, err
	}

	if path == registerPath {
		f.auth.EXPECT().Register(gomock.Any(), gomock.Any()).DoAndReturn(check)

		return
	}

	f.auth.EXPECT().Login(gomock.Any(), gomock.Any()).DoAndReturn(check)
}

func TestAuthenticationReturnsToken(t *testing.T) {
	t.Parallel()

	for _, path := range []string{registerPath, loginPath} {
		for _, secure := range []bool{false, true} {
			created := newFixture(t)
			created.secure = secure
			created.expect(path, "signed-token", nil)

			resp := created.post(t, path, jsonType+"; charset=utf-8", validBody)

			require.Equal(t, http.StatusOK, resp.Code, path)
			assert.Equal(t, "Bearer signed-token", resp.Header().Get("Authorization"))

			cookies := resp.Result().Cookies()
			require.Len(t, cookies, 1)
			assert.Equal(t, "token", cookies[0].Name)
			assert.Equal(t, "signed-token", cookies[0].Value)
			assert.Equal(t, "/", cookies[0].Path)
			assert.Equal(t, 86400, cookies[0].MaxAge)
			assert.True(t, cookies[0].HttpOnly)
			assert.Equal(t, secure, cookies[0].Secure)
			assert.Equal(t, http.SameSiteLaxMode, cookies[0].SameSite)
		}
	}
}

func TestAuthenticationErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		path   string
		err    error
		status int
	}{
		{path: registerPath, err: entities.ErrConflict, status: http.StatusConflict},
		{path: registerPath, err: errors.New("database"), status: http.StatusInternalServerError},
		{path: loginPath, err: entities.ErrUnauthorized, status: http.StatusUnauthorized},
		{path: loginPath, err: errors.New("database"), status: http.StatusInternalServerError},
	}

	for _, test := range tests {
		created := newFixture(t)
		created.expect(test.path, "", test.err)

		resp := created.post(t, test.path, jsonType, validBody)

		assert.Equal(t, test.status, resp.Code, test.path)
		assert.Empty(t, resp.Header().Get("Authorization"))
		assert.Empty(t, resp.Result().Cookies())
	}
}

func TestAuthenticationRejectsInvalidRequest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		contentType string
		body        string
	}{
		{name: "no content type", body: validBody},
		{name: "wrong content type", contentType: "text/plain", body: validBody},
		{name: "empty body", contentType: jsonType},
		{name: "broken JSON", contentType: jsonType, body: "{"},
		{name: "trailing data", contentType: jsonType, body: validBody + "{}"},
		{name: "null", contentType: jsonType, body: "null"},
		{name: "numeric login", contentType: jsonType, body: `{"login":1,"password":"secret"}`},
		{name: "empty login", contentType: jsonType, body: `{"password":"secret"}`},
		{name: "empty password", contentType: jsonType, body: `{"login":"user"}`},
		{name: "null character", contentType: jsonType, body: `{"login":"a\u0000b","password":"secret"}`},
		{name: "long password", contentType: jsonType,
			body: `{"login":"user","password":"` + strings.Repeat("a", 73) + `"}`},
		{name: "too large", contentType: jsonType,
			body: `{"login":"` + strings.Repeat("a", 1<<20) + `","password":"secret"}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			for _, path := range []string{registerPath, loginPath} {
				resp := newFixture(t).post(t, path, test.contentType, test.body)

				assert.Equal(t, http.StatusBadRequest, resp.Code, path)
			}
		})
	}
}
