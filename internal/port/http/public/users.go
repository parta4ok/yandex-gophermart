package public

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/toolkit/middleware"
)

// credentialsRequest — тело запросов регистрации и входа.
type credentialsRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

// register регистрирует пользователя и сразу аутентифицирует его.
func (s *Server) register(resp http.ResponseWriter, req *http.Request) {
	s.authenticate(resp, req, s.dependencies.Auth.Register)
}

// login выполняет вход пользователя.
func (s *Server) login(resp http.ResponseWriter, req *http.Request) {
	s.authenticate(resp, req, s.dependencies.Auth.Login)
}

// authenticate разбирает учётные данные, получает по ним токен действием action
// и передаёт его клиенту.
func (s *Server) authenticate(
	resp http.ResponseWriter,
	req *http.Request,
	action func(context.Context, entities.Credentials) (string, error),
) {
	credentials, err := s.readCredentials(req)
	if err != nil {
		s.errors.Respond(resp, req, err)

		return
	}

	token, err := action(req.Context(), credentials)
	if err != nil {
		s.errors.Respond(resp, req, err)

		return
	}

	s.sendToken(resp, token)
}

// readCredentials читает пару логин и пароль из тела запроса.
func (s *Server) readCredentials(req *http.Request) (entities.Credentials, error) {
	body, err := s.readBody(req, mediaTypeJSON)
	if err != nil {
		return entities.Credentials{}, errors.Wrap(err, "read credentials")
	}

	var payload credentialsRequest
	if err = json.Unmarshal(body, &payload); err != nil {
		// Текст ошибки разбора может содержать фрагменты тела с паролем.
		return entities.Credentials{}, errors.Wrap(entities.ErrInvalidParam, "read credentials: invalid JSON")
	}

	credentials, err := entities.NewCredentials(payload.Login, payload.Password)
	if err != nil {
		return entities.Credentials{}, errors.Wrap(err, "read credentials")
	}

	return credentials, nil
}

// sendToken передаёт токен в заголовке и в cookie и отвечает статусом 200.
func (s *Server) sendToken(resp http.ResponseWriter, token string) {
	resp.Header().Set(middleware.HeaderAuthorization, middleware.BearerPrefix+token)
	http.SetCookie(resp, &http.Cookie{
		Name:     middleware.TokenCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(s.dependencies.Tokens.TokenTTL().Seconds()),
		HttpOnly: true,
		Secure:   s.dependencies.Cookies.CookieSecure(),
		SameSite: http.SameSiteLaxMode,
	})
	resp.WriteHeader(http.StatusOK)
}
