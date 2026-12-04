package cases

import (
	"context"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

// decoyPassword — пароль, из которого получается фиктивный хеш для входа с
// неизвестным логином.
const decoyPassword = "decoy password"

// AuthService регистрирует пользователей и выполняет вход.
type AuthService struct {
	storage   UserStorage
	hasher    PasswordHasher
	tokens    TokenService
	decoyHash string
}

// NewAuthService создаёт сервис аутентификации и подготавливает фиктивный хеш.
// Возвращает ошибку entities.ErrInvalidParam, если какая-либо зависимость не
// задана, и ошибку хеширования, если фиктивный хеш получить не удалось.
func NewAuthService(
	ctx context.Context,
	storage UserStorage,
	hasher PasswordHasher,
	tokens TokenService,
) (*AuthService, error) {
	if storage == nil || hasher == nil || tokens == nil {
		return nil, errors.Wrap(entities.ErrInvalidParam, "new auth service: dependency is nil")
	}

	decoyHash, err := hasher.Hash(ctx, decoyPassword)
	if err != nil {
		return nil, errors.Wrap(err, "new auth service: hash decoy password")
	}

	return &AuthService{storage: storage, hasher: hasher, tokens: tokens, decoyHash: decoyHash}, nil
}

// Register создаёт пользователя и сразу аутентифицирует его, возвращая токен.
// Возвращает ошибку entities.ErrInvalidParam при недопустимых учётных данных и
// entities.ErrConflict, если логин занят.
func (s *AuthService) Register(ctx context.Context, credentials entities.Credentials) (string, error) {
	if err := credentials.Validate(); err != nil {
		return "", errors.Wrap(err, "register")
	}

	passwordHash, err := s.hasher.Hash(ctx, credentials.Password())
	if err != nil {
		return "", errors.Wrap(err, "register: hash password")
	}

	user, err := entities.NewUser(credentials.Login(), passwordHash)
	if err != nil {
		return "", errors.Wrap(err, "register")
	}

	if err = s.storage.CreateUser(ctx, user); err != nil {
		return "", errors.Wrap(err, "register: create user")
	}

	token, err := s.tokens.Issue(ctx, user.ID())
	if err != nil {
		return "", errors.Wrap(err, "register: issue token")
	}

	return token, nil
}

// Login проверяет пару логин и пароль и возвращает токен пользователя.
// Возвращает ошибку entities.ErrInvalidParam при недопустимых учётных данных и
// entities.ErrUnauthorized, если логин неизвестен или пароль неверен.
func (s *AuthService) Login(ctx context.Context, credentials entities.Credentials) (string, error) {
	if err := credentials.Validate(); err != nil {
		return "", errors.Wrap(err, "login")
	}

	user, err := s.storage.UserByLogin(ctx, credentials.Login())
	if errors.Is(err, entities.ErrNotFound) {
		return "", s.rejectUnknownLogin(ctx, credentials.Password())
	}

	if err != nil {
		return "", errors.Wrap(err, "login: find user")
	}

	if err = s.hasher.Compare(ctx, user.PasswordHash(), credentials.Password()); err != nil {
		return "", errors.Wrap(err, "login: compare password")
	}

	token, err := s.tokens.Issue(ctx, user.ID())
	if err != nil {
		return "", errors.Wrap(err, "login: issue token")
	}

	return token, nil
}

// rejectUnknownLogin отвечает на вход с неизвестным логином так же, как на
// неверный пароль, и тратит на это столько же времени: иначе по времени ответа
// можно узнать, зарегистрирован ли логин.
func (s *AuthService) rejectUnknownLogin(ctx context.Context, password string) error {
	err := s.hasher.Compare(ctx, s.decoyHash, password)
	if err != nil && !errors.Is(err, entities.ErrUnauthorized) {
		return errors.Wrap(err, "login: compare password")
	}

	return errors.Wrap(entities.ErrUnauthorized, "login: unknown login")
}
