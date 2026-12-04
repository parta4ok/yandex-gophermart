package port

import (
	"context"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

//go:generate go tool mockgen -source=auth.go -destination=mocks/auth.go -package=mocks

// AuthService регистрирует пользователей и выполняет вход.
type AuthService interface {
	// Register создаёт пользователя и возвращает его токен. Возвращает ошибку
	// entities.ErrInvalidParam при недопустимых учётных данных и
	// entities.ErrConflict, если логин занят.
	Register(ctx context.Context, credentials entities.Credentials) (string, error)
	// Login возвращает токен пользователя по паре логин и пароль. Возвращает
	// ошибку entities.ErrInvalidParam при недопустимых учётных данных и
	// entities.ErrUnauthorized, если логин неизвестен или пароль неверен.
	Login(ctx context.Context, credentials entities.Credentials) (string, error)
}
