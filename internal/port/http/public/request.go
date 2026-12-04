package public

import (
	"io"
	"mime"
	"net/http"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

// readBody проверяет тип содержимого запроса и читает тело целиком. Любое
// нарушение, включая слишком большое или повреждённое тело, означает ошибку
// entities.ErrInvalidParam.
func (s *Server) readBody(req *http.Request, mediaType string) ([]byte, error) {
	actual, _, err := mime.ParseMediaType(req.Header.Get(headerContentType))
	if err != nil || actual != mediaType {
		return nil, errors.Wrapf(entities.ErrInvalidParam, "content type is not %s", mediaType)
	}

	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, errors.Wrapf(entities.ErrInvalidParam, "read body: %v", err)
	}

	return body, nil
}
