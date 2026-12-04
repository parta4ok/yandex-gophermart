// Package jwt выпускает и проверяет токены аутентификации в формате JSON Web
// Token с подписью HS256.
package jwt

import (
	"context"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/toolkit/config"
)

// TokenService выпускает и проверяет токены пользователей. Токен содержит
// идентификатор пользователя, время выпуска и окончания действия.
type TokenService struct {
	key []byte
	ttl time.Duration
}

// NewTokenService создаёт TokenService. Возвращает ошибку
// entities.ErrInvalidParam, если настройки не заданы, ключ пуст или срок жизни
// токена не положителен.
func NewTokenService(settings config.TokenConfig) (*TokenService, error) {
	if settings == nil || len(settings.SigningKey()) == 0 || settings.TokenTTL() <= 0 {
		return nil, errors.Wrap(entities.ErrInvalidParam, "new token service: invalid settings")
	}

	return &TokenService{key: settings.SigningKey(), ttl: settings.TokenTTL()}, nil
}

// Issue выпускает токен пользователя.
func (s *TokenService) Issue(ctx context.Context, userID int64) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", errors.Wrap(err, "issue token")
	}

	if userID <= 0 {
		return "", errors.Wrap(entities.ErrInvalidParam, "issue token: user id is not positive")
	}

	issuedAt := time.Now()
	claims := jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(userID, 10),
		IssuedAt:  jwt.NewNumericDate(issuedAt),
		ExpiresAt: jwt.NewNumericDate(issuedAt.Add(s.ttl)),
	}

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.key)
	if err != nil {
		return "", errors.Wrap(err, "issue token: sign")
	}

	return token, nil
}

// Verify возвращает идентификатор владельца токена. Возвращает ошибку
// entities.ErrUnauthorized, если токен повреждён, истёк, не имеет срока
// действия, подписан другим ключом или алгоритмом.
func (s *TokenService) Verify(ctx context.Context, token string) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, errors.Wrap(err, "verify token")
	}

	claims := jwt.RegisteredClaims{}

	_, err := jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return s.key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return 0, errors.Wrapf(entities.ErrUnauthorized, "verify token: %v", err)
	}

	userID, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || userID <= 0 {
		return 0, errors.Wrap(entities.ErrUnauthorized, "verify token: invalid subject")
	}

	return userID, nil
}
