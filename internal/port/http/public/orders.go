package public

import (
	"net/http"
	"strings"
	"time"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

// orderResponse — заказ в списке заказов.
type orderResponse struct {
	Number     string          `json:"number"`
	Status     string          `json:"status"`
	Accrual    *entities.Money `json:"accrual,omitempty"`
	UploadedAt string          `json:"uploaded_at"`
}

// uploadOrder принимает номер заказа на расчёт: 202 для нового номера и 200 для
// уже загруженного этим пользователем.
func (s *Server) uploadOrder(resp http.ResponseWriter, req *http.Request) {
	userID, err := s.userID(req)
	if err != nil {
		s.errors.Respond(resp, req, err)

		return
	}

	number, err := s.readOrderNumber(req)
	if err != nil {
		s.errors.Respond(resp, req, err)

		return
	}

	if err = s.dependencies.Orders.Upload(req.Context(), userID, number); err != nil {
		s.errors.Respond(resp, req, err)

		return
	}

	resp.WriteHeader(http.StatusAccepted)
}

// listOrders отдаёт заказы пользователя от новых к старым.
func (s *Server) listOrders(resp http.ResponseWriter, req *http.Request) {
	userID, err := s.userID(req)
	if err != nil {
		s.errors.Respond(resp, req, err)

		return
	}

	orders, err := s.dependencies.Orders.List(req.Context(), userID)
	if err != nil {
		s.errors.Respond(resp, req, err)

		return
	}

	payload := make([]orderResponse, 0, len(orders))
	for _, order := range orders {
		payload = append(payload, s.orderResponse(order))
	}

	s.sendList(resp, req, payload, len(payload))
}

// readOrderNumber читает номер заказа из текстового тела, отбрасывая пробельные
// символы по краям. Пустое тело означает неверный формат запроса.
func (s *Server) readOrderNumber(req *http.Request) (string, error) {
	body, err := s.readBody(req, mediaTypeText)
	if err != nil {
		return "", errors.Wrap(err, "read order number")
	}

	number := strings.TrimSpace(string(body))
	if number == "" {
		return "", errors.Wrap(entities.ErrInvalidParam, "read order number: body is empty")
	}

	return number, nil
}

// orderResponse переводит заказ в формат ответа. Поле начисления присутствует,
// только если начисление есть.
func (s *Server) orderResponse(order *entities.Order) orderResponse {
	result := orderResponse{
		Number:     order.Number().String(),
		Status:     string(order.Status()),
		UploadedAt: order.UploadedAt().Format(time.RFC3339),
	}

	if accrual := order.Accrual(); !accrual.IsZero() {
		result.Accrual = &accrual
	}

	return result
}
