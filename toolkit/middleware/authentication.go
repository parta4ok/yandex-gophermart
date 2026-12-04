package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/toolkit/logger"
)

//go:generate go tool mockgen -source=authentication.go -destination=mocks/authentication.go -package=mocks

// TokenVerifier проверяет токены аутентификации.
type TokenVerifier interface {
	// Verify возвращает идентификатор владельца действующего токена и ошибку,
	// если токен недействителен.
	Verify(ctx context.Context, token string) (int64, error)
}

// Authentication пропускает только запросы с действующим токеном и помещает
// пользователя в контекст. Токен берётся из заголовка Authorization по схеме
// Bearer или из cookie. Если заголовок присутствует, cookie не проверяется.
type Authentication struct {
	verifier TokenVerifier
	log      logger.Logger
}

// NewAuthentication создаёт обработчик аутентификации. Возвращает ошибку
// ErrInvalidParam, если зависимость не задана.
func NewAuthentication(verifier TokenVerifier, log logger.Logger) (*Authentication, error) {
	if verifier == nil || log == nil {
		return nil, errors.Wrap(ErrInvalidParam, "new authentication: dependency is nil")
	}

	return &Authentication{verifier: verifier, log: log}, nil
}

// Handler оборачивает next проверкой токена. Запрос без действующего токена
// получает ответ 401.
func (a *Authentication) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		token, found := a.token(req)
		if !found {
			a.reject(resp, req, "token is missing")

			return
		}

		userID, err := a.verifier.Verify(req.Context(), token)
		if err != nil {
			a.reject(resp, req, err.Error())

			return
		}

		next.ServeHTTP(resp, req.WithContext(NewUserContext(req.Context(), userID)))
	})
}

// token возвращает токен запроса. Второе значение равно false, если токена нет
// или заголовок Authorization использует другую схему.
func (a *Authentication) token(req *http.Request) (string, bool) {
	if values := req.Header.Values(HeaderAuthorization); len(values) > 0 {
		scheme, token, _ := strings.Cut(values[0], " ")
		token = strings.TrimSpace(token)

		return token, strings.EqualFold(scheme+" ", BearerPrefix) && token != ""
	}

	cookie, err := req.Cookie(TokenCookieName)
	if err != nil || cookie.Value == "" {
		return "", false
	}

	return cookie.Value, true
}

// reject отвечает статусом 401. Токен в журнал не записывается.
func (a *Authentication) reject(resp http.ResponseWriter, req *http.Request, reason string) {
	a.log.Debug("request is not authenticated", "uri", req.RequestURI, "reason", reason)
	http.Error(resp, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
}
