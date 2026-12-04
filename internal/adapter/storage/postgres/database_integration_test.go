//go:build integration

package postgres_test

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/internal/adapter/storage/postgres"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger/noop"
)

// database — отдельная временная база данных одного теста.
type database struct {
	uri string
}

// newDatabase создаёт пустую базу на сервере из TEST_DATABASE_URI и удаляет её
// по окончании теста.
func newDatabase(t *testing.T) database {
	t.Helper()

	serverURI := os.Getenv("TEST_DATABASE_URI")
	require.NotEmpty(t, serverURI, "set TEST_DATABASE_URI, see docker-compose.test.yml")

	parsed, err := url.Parse(serverURI)
	require.NoError(t, err)

	name := "gophermart_test_" + strings.ToLower(rand.Text())
	server := database{uri: serverURI}
	server.exec(t, "CREATE DATABASE "+name)
	t.Cleanup(func() { server.exec(t, "DROP DATABASE "+name+" WITH (FORCE)") })

	parsed.Path = "/" + name

	return database{uri: parsed.String()}
}

// exec выполняет запрос отдельным соединением. Использует собственный контекст,
// потому что вызывается и при очистке после теста.
func (d database) exec(t *testing.T, query string, args ...any) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	connection, err := pgx.Connect(ctx, d.uri)
	require.NoError(t, err)

	defer func() { require.NoError(t, connection.Close(ctx)) }()

	_, err = connection.Exec(ctx, query, args...)
	require.NoError(t, err)
}

// count возвращает число, полученное запросом.
func (d database) count(t *testing.T, query string, args ...any) int64 {
	t.Helper()

	connection, err := pgx.Connect(t.Context(), d.uri)
	require.NoError(t, err)

	defer func() { require.NoError(t, connection.Close(t.Context())) }()

	var result int64
	require.NoError(t, connection.QueryRow(t.Context(), query, args...).Scan(&result))

	return result
}

// start возвращает запущенное хранилище этой базы.
func (d database) start(t *testing.T) *postgres.Storage {
	t.Helper()

	storage, err := postgres.NewStorage(settings(t, d.uri), noop.NewLogger())
	require.NoError(t, err)
	require.NoError(t, storage.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, storage.Stop(context.Background())) })

	return storage
}
