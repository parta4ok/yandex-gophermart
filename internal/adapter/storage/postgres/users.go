package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

// uniqueViolation — код ошибки PostgreSQL о нарушении уникальности.
const uniqueViolation = "23505"

const (
	insertUserQuery = `INSERT INTO users (login, password_hash) VALUES ($1, $2) RETURNING id`

	insertBalanceQuery = `INSERT INTO balances (user_id) VALUES ($1)`

	selectUserByLoginQuery = `SELECT id, login, password_hash FROM users WHERE login = $1`
)

// CreateUser сохраняет пользователя вместе с пустым счётом в одной транзакции и
// назначает ему идентификатор. Возвращает ошибку entities.ErrConflict, если
// логин занят.
func (s *Storage) CreateUser(ctx context.Context, user *entities.User) error {
	if user == nil {
		return errors.Wrap(entities.ErrInvalidParam, "create user: user is nil")
	}

	var id int64

	err := s.inTransaction(ctx, func(transaction pgx.Tx) error {
		row := transaction.QueryRow(ctx, insertUserQuery, user.Login(), user.PasswordHash())
		if err := row.Scan(&id); err != nil {
			return s.userInsertError(err)
		}

		if _, err := transaction.Exec(ctx, insertBalanceQuery, id); err != nil {
			return errors.Wrap(err, "insert balance")
		}

		return nil
	})
	if err != nil {
		return errors.Wrap(err, "create user")
	}

	if err = user.SetID(id); err != nil {
		return errors.Wrap(err, "create user")
	}

	return nil
}

// UserByLogin возвращает пользователя с точно таким логином или ошибку
// entities.ErrNotFound.
func (s *Storage) UserByLogin(ctx context.Context, login string) (*entities.User, error) {
	if s.pool == nil {
		return nil, errors.Wrap(errNotStarted, "user by login")
	}

	var (
		id           int64
		storedLogin  string
		passwordHash string
	)

	err := s.pool.QueryRow(ctx, selectUserByLoginQuery, login).Scan(&id, &storedLogin, &passwordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errors.Wrap(entities.ErrNotFound, "user by login")
	}

	if err != nil {
		return nil, errors.Wrap(err, "user by login: query")
	}

	user, err := entities.NewUser(storedLogin, passwordHash)
	if err != nil {
		return nil, errors.Wrap(err, "user by login: restore user")
	}

	if err = user.SetID(id); err != nil {
		return nil, errors.Wrap(err, "user by login: restore user")
	}

	return user, nil
}

// userInsertError переводит ошибку вставки пользователя: нарушение
// уникальности означает занятый логин.
func (s *Storage) userInsertError(err error) error {
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) && postgresError.Code == uniqueViolation {
		return errors.Wrap(entities.ErrConflict, "login is taken")
	}

	return errors.Wrap(err, "insert user")
}
