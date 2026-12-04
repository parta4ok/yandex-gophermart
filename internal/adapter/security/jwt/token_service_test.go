package jwt_test

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	golangjwt "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/internal/adapter/security/jwt"
	"github.com/parta4ok/yandex-gophermart/internal/cases"
	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/toolkit/config/mocks"
)

var _ cases.TokenService = (*jwt.TokenService)(nil)

const key = "0123456789012345678901234567890123456789"

func settings(t *testing.T, signingKey string, ttl time.Duration) *mocks.MockTokenConfig {
	t.Helper()

	config := mocks.NewMockTokenConfig(gomock.NewController(t))
	config.EXPECT().SigningKey().Return([]byte(signingKey)).AnyTimes()
	config.EXPECT().TokenTTL().Return(ttl).AnyTimes()

	return config
}

func newService(t *testing.T, signingKey string) *jwt.TokenService {
	t.Helper()

	service, err := jwt.NewTokenService(settings(t, signingKey, time.Hour))
	require.NoError(t, err)

	return service
}

func TestIssueAndVerify(t *testing.T) {
	t.Parallel()

	service := newService(t, key)

	token, err := service.Issue(t.Context(), 42)
	require.NoError(t, err)

	userID, err := service.Verify(t.Context(), token)
	require.NoError(t, err)
	assert.Equal(t, int64(42), userID)
}

func TestTokenExpires(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		service := newService(t, key)

		token, err := service.Issue(t.Context(), 42)
		require.NoError(t, err)

		time.Sleep(time.Hour - time.Second)

		_, err = service.Verify(t.Context(), token)
		require.NoError(t, err)

		time.Sleep(2 * time.Second)

		_, err = service.Verify(t.Context(), token)
		require.ErrorIs(t, err, entities.ErrUnauthorized)
	})
}

func sign(t *testing.T, method golangjwt.SigningMethod, claims golangjwt.RegisteredClaims, signingKey any) string {
	t.Helper()

	token, err := golangjwt.NewWithClaims(method, claims).SignedString(signingKey)
	require.NoError(t, err)

	return token
}

func TestVerifyRejectsInvalidTokens(t *testing.T) {
	t.Parallel()

	expires := golangjwt.NewNumericDate(time.Now().Add(time.Hour))
	valid := golangjwt.RegisteredClaims{Subject: "42", ExpiresAt: expires}

	foreign, err := newService(t, strings.Repeat("x", 40)).Issue(t.Context(), 42)
	require.NoError(t, err)

	genuine, err := newService(t, key).Issue(t.Context(), 42)
	require.NoError(t, err)

	tokens := map[string]string{
		"empty":           "",
		"garbage":         "garbage",
		"damaged":         genuine[:len(genuine)-2],
		"foreign key":     foreign,
		"other algorithm": sign(t, golangjwt.SigningMethodHS512, valid, []byte(key)),
		"unsigned":        sign(t, golangjwt.SigningMethodNone, valid, golangjwt.UnsafeAllowNoneSignatureType),
		"no expiration":   sign(t, golangjwt.SigningMethodHS256, golangjwt.RegisteredClaims{Subject: "42"}, []byte(key)),
		"textual subject": sign(t, golangjwt.SigningMethodHS256,
			golangjwt.RegisteredClaims{Subject: "admin", ExpiresAt: expires}, []byte(key)),
		"zero subject": sign(t, golangjwt.SigningMethodHS256,
			golangjwt.RegisteredClaims{Subject: "0", ExpiresAt: expires}, []byte(key)),
	}

	service := newService(t, key)

	for name, token := range tokens {
		_, err = service.Verify(t.Context(), token)

		require.ErrorIs(t, err, entities.ErrUnauthorized, name)
	}
}

func TestTokenServiceFailures(t *testing.T) {
	t.Parallel()

	_, err := jwt.NewTokenService(nil)
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = jwt.NewTokenService(settings(t, "", time.Hour))
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = jwt.NewTokenService(settings(t, key, 0))
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	service := newService(t, key)

	_, err = service.Issue(t.Context(), 0)
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = service.Issue(canceled, 1)
	require.ErrorIs(t, err, context.Canceled)

	_, err = service.Verify(canceled, "token")
	require.ErrorIs(t, err, context.Canceled)
}
