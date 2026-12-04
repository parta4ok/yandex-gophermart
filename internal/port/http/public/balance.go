package public

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

// balanceResponse — состояние накопительного счёта.
type balanceResponse struct {
	Current   entities.Money `json:"current"`
	Withdrawn entities.Money `json:"withdrawn"`
}

// withdrawRequest — запрос на списание баллов.
type withdrawRequest struct {
	Order string          `json:"order"`
	Sum   *entities.Money `json:"sum"`
}

// withdrawalResponse — списание в истории списаний.
type withdrawalResponse struct {
	Order       string         `json:"order"`
	Sum         entities.Money `json:"sum"`
	ProcessedAt string         `json:"processed_at"`
}

// getBalance отдаёт состояние накопительного счёта пользователя.
func (s *Server) getBalance(resp http.ResponseWriter, req *http.Request) {
	userID, err := s.userID(req)
	if err != nil {
		s.errors.Respond(resp, req, err)

		return
	}

	balance, err := s.dependencies.Balance.Balance(req.Context(), userID)
	if err != nil {
		s.errors.Respond(resp, req, err)

		return
	}

	s.sendJSON(resp, req, balanceResponse{Current: balance.Current(), Withdrawn: balance.Withdrawn()})
}

// withdraw списывает баллы в счёт оплаты нового заказа.
func (s *Server) withdraw(resp http.ResponseWriter, req *http.Request) {
	userID, err := s.userID(req)
	if err != nil {
		s.errors.Respond(resp, req, err)

		return
	}

	payload, err := s.readWithdrawal(req)
	if err != nil {
		s.errors.Respond(resp, req, err)

		return
	}

	if err = s.dependencies.Balance.Withdraw(req.Context(), userID, payload.Order, *payload.Sum); err != nil {
		s.errors.Respond(resp, req, err)

		return
	}

	resp.WriteHeader(http.StatusOK)
}

// listWithdrawals отдаёт списания пользователя от новых к старым.
func (s *Server) listWithdrawals(resp http.ResponseWriter, req *http.Request) {
	userID, err := s.userID(req)
	if err != nil {
		s.errors.Respond(resp, req, err)

		return
	}

	withdrawals, err := s.dependencies.Balance.Withdrawals(req.Context(), userID)
	if err != nil {
		s.errors.Respond(resp, req, err)

		return
	}

	payload := make([]withdrawalResponse, 0, len(withdrawals))
	for _, withdrawal := range withdrawals {
		payload = append(payload, withdrawalResponse{
			Order:       withdrawal.Number().String(),
			Sum:         withdrawal.Sum(),
			ProcessedAt: withdrawal.ProcessedAt().Format(time.RFC3339),
		})
	}

	s.sendList(resp, req, payload, len(payload))
}

// readWithdrawal читает запрос на списание. Сумма обязательна и должна быть
// числом не больше чем с двумя знаками после точки; номер заказа проверяется
// предметной областью.
func (s *Server) readWithdrawal(req *http.Request) (withdrawRequest, error) {
	body, err := s.readBody(req, mediaTypeJSON)
	if err != nil {
		return withdrawRequest{}, errors.Wrap(err, "read withdrawal")
	}

	var payload withdrawRequest
	if err = json.Unmarshal(body, &payload); err != nil {
		return withdrawRequest{}, errors.Wrapf(entities.ErrInvalidParam, "read withdrawal: %v", err)
	}

	if payload.Sum == nil {
		return withdrawRequest{}, errors.Wrap(entities.ErrInvalidParam, "read withdrawal: sum is missing")
	}

	return payload, nil
}
