package cases

import (
	"context"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

//go:generate go tool mockgen -source=auth_contracts.go -destination=mocks/auth_contracts.go -package=mocks

// UserStorage хранит зарегистрированных пользователей.
type UserStorage interface {
	// CreateUser сохраняет нового пользователя вместе с пустым накопительным
	// счётом и назначает ему идентификатор. Операция атомарна. Возвращает ошибку
	// entities.ErrConflict, если логин уже занят.
	CreateUser(ctx context.Context, user *entities.User) error
	// UserByLogin возвращает пользователя с точно таким логином. Возвращает
	// ошибку entities.ErrNotFound, если такого пользователя нет.
	UserByLogin(ctx context.Context, login string) (*entities.User, error)
}

// PasswordHasher необратимо хеширует пароли.
type PasswordHasher interface {
	// Hash возвращает хеш пароля с индивидуальной солью.
	Hash(ctx context.Context, password string) (string, error)
	// Compare проверяет, что хеш получен из пароля. Возвращает ошибку
	// entities.ErrUnauthorized, если пароль не подходит.
	Compare(ctx context.Context, hash, password string) error
}

// TokenService выпускает и проверяет токены аутентификации.
type TokenService interface {
	// Issue выпускает токен пользователя.
	Issue(ctx context.Context, userID int64) (string, error)
	// Verify возвращает идентификатор владельца токена. Возвращает ошибку
	// entities.ErrUnauthorized, если токен недействителен.
	Verify(ctx context.Context, token string) (int64, error)
}
