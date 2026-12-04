package public

import (
	"encoding/json"
	"net/http"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

// userID возвращает пользователя, от имени которого выполняется запрос, или
// ошибку entities.ErrUnauthorized.
func (s *Server) userID(req *http.Request) (int64, error) {
	userID, found := s.users.ID(req.Context())
	if !found {
		return 0, errors.Wrap(entities.ErrUnauthorized, "request has no user")
	}

	return userID, nil
}

// sendList отвечает списком из length элементов: 204 без тела, если он пуст.
func (s *Server) sendList(resp http.ResponseWriter, req *http.Request, payload any, length int) {
	if length == 0 {
		resp.WriteHeader(http.StatusNoContent)

		return
	}

	s.sendJSON(resp, req, payload)
}

// sendJSON отвечает статусом 200 с телом payload в формате JSON.
func (s *Server) sendJSON(resp http.ResponseWriter, req *http.Request, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		s.errors.Respond(resp, req, errors.Wrap(err, "encode response"))

		return
	}

	resp.Header().Set(headerContentType, mediaTypeJSON)

	if _, err = resp.Write(body); err != nil {
		s.log.Warn("write response", "uri", req.RequestURI, "error", err.Error())
	}
}
