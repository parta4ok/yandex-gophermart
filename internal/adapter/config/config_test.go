package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/internal/adapter/config"
	"github.com/parta4ok/yandex-gophermart/internal/entities"
	toolkit "github.com/parta4ok/yandex-gophermart/toolkit/config"
)

var (
	_ toolkit.HTTPServerConfig   = (*config.Config)(nil)
	_ toolkit.DatabaseConfig     = (*config.Config)(nil)
	_ toolkit.HTTPClientConfig   = (*config.Config)(nil)
	_ toolkit.WorkerPoolConfig   = (*config.Config)(nil)
	_ toolkit.TokenConfig        = (*config.Config)(nil)
	_ toolkit.CookieConfig       = (*config.Config)(nil)
	_ toolkit.LoggerConfig       = (*config.Config)(nil)
	_ toolkit.GracefulStopConfig = (*config.Config)(nil)
)

const (
	databaseURI = "postgres://localhost/gophermart"
	accrualURL  = "http://localhost:8081"
)

func requiredArgs(extra ...string) []string {
	return append([]string{"-d", databaseURI, "-r", accrualURL}, extra...)
}

func TestNewConfigDefaults(t *testing.T) {
	t.Parallel()

	loaded, err := config.NewConfig(requiredArgs(), nil)
	require.NoError(t, err)

	assert.Equal(t, "localhost:8080", loaded.Address())
	assert.Equal(t, databaseURI, loaded.DatabaseURI())
	assert.Equal(t, accrualURL, loaded.BaseURL())
	assert.True(t, loaded.SigningKeyIsPublic())
	assert.GreaterOrEqual(t, len(loaded.SigningKey()), 32)
	assert.Equal(t, 24*time.Hour, loaded.TokenTTL())
	assert.False(t, loaded.CookieSecure())
	assert.Equal(t, "info", loaded.LogLevel())
	assert.Equal(t, 5*time.Second, loaded.RequestTimeout())
	assert.Equal(t, 4, loaded.WorkerCount())
	assert.Equal(t, 32, loaded.BatchSize())
	assert.Equal(t, time.Second, loaded.PollInterval())
	assert.Equal(t, time.Second, loaded.RetryDelay())
	assert.Equal(t, 30*time.Second, loaded.LeaseDuration())
	assert.Greater(t, loaded.LeaseDuration(), loaded.RequestTimeout())
	assert.Equal(t, 10*time.Second, loaded.ShutdownTimeout())
}

func TestNewConfigFlags(t *testing.T) {
	t.Parallel()

	key := strings.Repeat("k", 32)
	loaded, err := config.NewConfig(requiredArgs(
		"-a", ":9000", "-s", key, "-token-ttl", "1h", "-cookie-secure", "-log-level", "debug"), nil)
	require.NoError(t, err)

	assert.Equal(t, ":9000", loaded.Address())
	assert.Equal(t, []byte(key), loaded.SigningKey())
	assert.False(t, loaded.SigningKeyIsPublic())
	assert.Equal(t, time.Hour, loaded.TokenTTL())
	assert.True(t, loaded.CookieSecure())
	assert.Equal(t, "debug", loaded.LogLevel())
}

func TestNewConfigEnvironmentOverridesFlags(t *testing.T) {
	t.Parallel()

	key := strings.Repeat("e", 40)
	loaded, err := config.NewConfig(
		requiredArgs("-a", ":9000", "-s", strings.Repeat("f", 32), "-token-ttl", "1h", "-cookie-secure"),
		[]string{
			"RUN_ADDRESS=:9100",
			"DATABASE_URI=postgres://env/db",
			"ACCRUAL_SYSTEM_ADDRESS=https://accrual.local/",
			"JWT_SECRET=" + key,
			"TOKEN_TTL=2h",
			"COOKIE_SECURE=false",
			"LOG_LEVEL=error",
			"UNRELATED=value",
			"MALFORMED",
		})
	require.NoError(t, err)

	assert.Equal(t, ":9100", loaded.Address())
	assert.Equal(t, "postgres://env/db", loaded.DatabaseURI())
	assert.Equal(t, "https://accrual.local", loaded.BaseURL())
	assert.Equal(t, []byte(key), loaded.SigningKey())
	assert.Equal(t, 2*time.Hour, loaded.TokenTTL())
	assert.False(t, loaded.CookieSecure())
	assert.Equal(t, "error", loaded.LogLevel())
}

func TestNewConfigFromEnvironmentOnly(t *testing.T) {
	t.Parallel()

	loaded, err := config.NewConfig(nil,
		[]string{"DATABASE_URI=" + databaseURI, "ACCRUAL_SYSTEM_ADDRESS=localhost:8081"})
	require.NoError(t, err)

	assert.Equal(t, accrualURL, loaded.BaseURL())
}

func TestNewConfigRejectsInvalidValues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		args    []string
		environ []string
		message string
	}{
		{name: "no database", args: []string{"-r", accrualURL}, message: "DATABASE_URI"},
		{name: "no accrual", args: []string{"-d", databaseURI}, message: "ACCRUAL_SYSTEM_ADDRESS"},
		{name: "short key", args: requiredArgs("-s", strings.Repeat("k", 31)), message: "JWT_SECRET"},
		{name: "empty key", args: requiredArgs(), environ: []string{"JWT_SECRET="}, message: "JWT_SECRET"},
		{name: "address without port", args: requiredArgs("-a", "localhost"), message: "RUN_ADDRESS"},
		{name: "address with a bad port", args: requiredArgs("-a", "localhost:http"), message: "RUN_ADDRESS"},
		{name: "empty address", args: requiredArgs(), environ: []string{"RUN_ADDRESS="}, message: "RUN_ADDRESS"},
		{name: "accrual with another scheme", args: []string{"-d", databaseURI, "-r", "ftp://host"},
			message: "ACCRUAL_SYSTEM_ADDRESS"},
		{name: "bad ttl", args: requiredArgs("-token-ttl", "day"), message: "TOKEN_TTL"},
		{name: "negative ttl", args: requiredArgs("-token-ttl", "-1h"), message: "TOKEN_TTL"},
		{name: "bad secure flag", args: requiredArgs("-cookie-secure=maybe"), message: "cookie-secure"},
		{name: "bad secure variable", args: requiredArgs(), environ: []string{"COOKIE_SECURE=maybe"},
			message: "COOKIE_SECURE"},
		{name: "bad log level", args: requiredArgs("-log-level", "loud"), message: "LOG_LEVEL"},
		{name: "unknown flag", args: requiredArgs("-unknown"), message: "unknown"},
		{name: "extra argument", args: requiredArgs("extra"), message: "unexpected arguments"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			loaded, err := config.NewConfig(test.args, test.environ)

			require.ErrorIs(t, err, entities.ErrInvalidParam)
			assert.Contains(t, err.Error(), test.message)
			assert.Nil(t, loaded)
		})
	}
}

func TestNewConfigErrorsDoNotRevealSecrets(t *testing.T) {
	t.Parallel()

	_, err := config.NewConfig(requiredArgs("-s", "short-secret"), nil)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "short-secret")

	_, err = config.NewConfig(requiredArgs("stray-secret"), nil)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "stray-secret")
}

func TestSigningKeyIsCopied(t *testing.T) {
	t.Parallel()

	loaded, err := config.NewConfig(requiredArgs(), nil)
	require.NoError(t, err)

	key := loaded.SigningKey()
	key[0] = 'X'

	assert.NotEqual(t, key, loaded.SigningKey())
}
