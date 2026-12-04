package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/toolkit/logger/noop"
	"github.com/parta4ok/yandex-gophermart/toolkit/middleware"
	"github.com/parta4ok/yandex-gophermart/toolkit/middleware/mocks"
)

func TestAuthentication(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		header   []string
		cookie   string
		verified string
		err      error
		status   int
	}{
		{name: "header", header: []string{"Bearer good"}, verified: "good", status: http.StatusOK},
		{name: "scheme in lower case", header: []string{"bearer good"}, verified: "good", status: http.StatusOK},
		{name: "cookie", cookie: "good", verified: "good", status: http.StatusOK},
		{name: "header wins", header: []string{"Bearer first"}, cookie: "second", verified: "first",
			status: http.StatusOK},
		{name: "invalid header token with a cookie", header: []string{"Bearer bad"}, cookie: "good",
			verified: "bad", err: errors.New("invalid"), status: http.StatusUnauthorized},
		{name: "invalid cookie", cookie: "bad", verified: "bad", err: errors.New("invalid"),
			status: http.StatusUnauthorized},
		{name: "other scheme with a cookie", header: []string{"Basic dXNlcg=="}, cookie: "good",
			status: http.StatusUnauthorized},
		{name: "empty header with a cookie", header: []string{""}, cookie: "good", status: http.StatusUnauthorized},
		{name: "token without scheme", header: []string{"good"}, status: http.StatusUnauthorized},
		{name: "empty bearer token", header: []string{"Bearer   "}, status: http.StatusUnauthorized},
		{name: "empty cookie", cookie: "", status: http.StatusUnauthorized},
		{name: "nothing", status: http.StatusUnauthorized},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			verifier := mocks.NewMockTokenVerifier(gomock.NewController(t))
			if test.verified != "" {
				verifier.EXPECT().Verify(gomock.Any(), test.verified).Return(int64(7), test.err)
			}

			authentication, err := middleware.NewAuthentication(verifier, noop.NewLogger())
			require.NoError(t, err)

			var userID int64

			handler := authentication.Handler(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
				userID, _ = middleware.NewUsers().ID(req.Context())
			}))

			req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
			for _, value := range test.header {
				req.Header.Add("Authorization", value)
			}

			if test.cookie != "" {
				req.AddCookie(&http.Cookie{Name: "token", Value: test.cookie})
			}

			resp := serve(handler, req)

			assert.Equal(t, test.status, resp.Code)

			if test.status == http.StatusOK {
				assert.Equal(t, int64(7), userID)

				return
			}

			assert.Zero(t, userID)
		})
	}
}

func TestNewAuthenticationRejectsNilDependencies(t *testing.T) {
	t.Parallel()

	_, err := middleware.NewAuthentication(nil, noop.NewLogger())
	require.ErrorIs(t, err, middleware.ErrInvalidParam)

	_, err = middleware.NewAuthentication(mocks.NewMockTokenVerifier(gomock.NewController(t)), nil)
	require.ErrorIs(t, err, middleware.ErrInvalidParam)
}
