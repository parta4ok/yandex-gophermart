//go:build integration

package postgres_test

import (
	"database/sql"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	migratepgx "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	migrations "github.com/parta4ok/yandex-gophermart/pkg/migrations/postgres"
)

const countTablesQuery = `SELECT count(*) FROM information_schema.tables
	WHERE table_schema = 'public' AND table_name <> 'schema_migrations'`

func TestMigrationsUpAndDown(t *testing.T) {
	t.Parallel()

	temporary := newDatabase(t)

	connection, err := sql.Open("pgx", temporary.uri)
	require.NoError(t, err)

	source, err := iofs.New(migrations.FS, ".")
	require.NoError(t, err)

	driver, err := migratepgx.WithInstance(connection, &migratepgx.Config{})
	require.NoError(t, err)

	migrator, err := migrate.NewWithInstance("iofs", source, "pgx5", driver)
	require.NoError(t, err)

	t.Cleanup(func() {
		sourceErr, databaseErr := migrator.Close()
		require.NoError(t, sourceErr)
		require.NoError(t, databaseErr)
	})

	require.NoError(t, migrator.Up())
	assert.Positive(t, temporary.count(t, countTablesQuery))

	require.NoError(t, migrator.Down())
	assert.Zero(t, temporary.count(t, countTablesQuery))

	require.NoError(t, migrator.Up())
}

func TestStorageStartKeepsData(t *testing.T) {
	t.Parallel()

	temporary := newDatabase(t)
	temporary.start(t)
	temporary.exec(t, "INSERT INTO users (login, password_hash) VALUES ('user', 'hash')")

	temporary.start(t)

	assert.Equal(t, int64(1), temporary.count(t, "SELECT count(*) FROM users"))
}
