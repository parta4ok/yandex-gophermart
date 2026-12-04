package postgres

import (
	"context"
	"database/sql"

	"github.com/golang-migrate/migrate/v4"
	migratepgx "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/jackc/pgx/v5/stdlib" // регистрирует драйвер pgx для database/sql
	"github.com/pkg/errors"

	migrations "github.com/parta4ok/yandex-gophermart/pkg/migrations/postgres"
)

// migrate применяет все непримененные миграции. Одновременные запуски
// безопасны: библиотека миграций берёт блокировку в базе данных.
func (s *Storage) migrate(ctx context.Context) (err error) {
	database, err := sql.Open("pgx", s.uri)
	if err != nil {
		return errors.Wrap(err, "migrate: open database")
	}

	defer func() {
		if closeErr := database.Close(); closeErr != nil && err == nil {
			err = errors.Wrap(closeErr, "migrate: close database")
		}
	}()

	if err = database.PingContext(ctx); err != nil {
		return errors.Wrap(err, "migrate: ping database")
	}

	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return errors.Wrap(err, "migrate: read migrations")
	}

	driver, err := migratepgx.WithInstance(database, &migratepgx.Config{})
	if err != nil {
		return errors.Wrap(err, "migrate: create driver")
	}

	migrator, err := migrate.NewWithInstance("iofs", source, "pgx5", driver)
	if err != nil {
		return errors.Wrap(err, "migrate: create migrator")
	}

	if err = migrator.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return errors.Wrap(err, "migrate: apply migrations")
	}

	return nil
}
