package public_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

const (
	balancePath     = "/api/user/balance"
	withdrawPath    = "/api/user/balance/withdraw"
	withdrawalsPath = "/api/user/withdrawals"
	withdrawBody    = `{"order":"2377225624","sum":751.5}`
)

func amount(t *testing.T, kopecks int64) entities.Money {
	t.Helper()

	money, err := entities.NewMoney(kopecks)
	require.NoError(t, err)

	return money
}

func TestGetBalance(t *testing.T) {
	t.Parallel()

	created := newFixture(t)
	created.balance.EXPECT().Balance(gomock.Any(), testUserID).
		Return(entities.NewBalance(amount(t, 50050), amount(t, 4200)), nil)

	resp := created.do(t, http.MethodGet, balancePath, "", http.NoBody)

	require.Equal(t, http.StatusOK, resp.Code)
	assert.Equal(t, jsonType, resp.Header().Get("Content-Type"))
	assert.Equal(t, `{"current":500.5,"withdrawn":42}`, resp.Body.String())

	created.balance.EXPECT().Balance(gomock.Any(), testUserID).Return(&entities.Balance{}, nil)
	resp = created.do(t, http.MethodGet, balancePath, "", http.NoBody)
	assert.Equal(t, `{"current":0,"withdrawn":0}`, resp.Body.String())

	created.balance.EXPECT().Balance(gomock.Any(), testUserID).Return(nil, errors.New("database"))
	resp = created.do(t, http.MethodGet, balancePath, "", http.NoBody)
	assert.Equal(t, http.StatusInternalServerError, resp.Code)
}

func TestWithdrawStatuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		err    error
		status int
	}{
		{name: "success", status: http.StatusOK},
		{name: "insufficient funds", err: entities.ErrInsufficientFunds, status: http.StatusPaymentRequired},
		{name: "invalid number", err: entities.ErrInvalidOrderNumber, status: http.StatusUnprocessableEntity},
		{name: "zero sum", err: entities.ErrInvalidParam, status: http.StatusBadRequest},
		{name: "failure", err: errors.New("database"), status: http.StatusInternalServerError},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			created := newFixture(t)
			created.balance.EXPECT().Withdraw(gomock.Any(), testUserID, "2377225624", amount(t, 75150)).
				Return(test.err)

			assert.Equal(t, test.status, created.post(t, withdrawPath, jsonType, withdrawBody).Code)
		})
	}
}

func TestWithdrawPassesMissingOrderToValidation(t *testing.T) {
	t.Parallel()

	created := newFixture(t)
	created.balance.EXPECT().Withdraw(gomock.Any(), testUserID, "", amount(t, 100)).
		Return(entities.ErrInvalidOrderNumber)

	assert.Equal(t, http.StatusUnprocessableEntity, created.post(t, withdrawPath, jsonType, `{"sum":1}`).Code)
}

func TestWithdrawRejectsInvalidRequest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		contentType string
		body        string
	}{
		{name: "wrong content type", contentType: textType, body: withdrawBody},
		{name: "broken JSON", contentType: jsonType, body: "{"},
		{name: "missing sum", contentType: jsonType, body: `{"order":"2377225624"}`},
		{name: "null sum", contentType: jsonType, body: `{"order":"2377225624","sum":null}`},
		{name: "textual sum", contentType: jsonType, body: `{"order":"2377225624","sum":"5"}`},
		{name: "negative sum", contentType: jsonType, body: `{"order":"2377225624","sum":-5}`},
		{name: "extra decimals", contentType: jsonType, body: `{"order":"2377225624","sum":1.005}`},
		{name: "huge sum", contentType: jsonType, body: `{"order":"2377225624","sum":1e30}`},
		{name: "numeric order", contentType: jsonType, body: `{"order":2377225624,"sum":5}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			resp := newFixture(t).post(t, withdrawPath, test.contentType, test.body)

			assert.Equal(t, http.StatusBadRequest, resp.Code)
		})
	}
}

func TestListWithdrawals(t *testing.T) {
	t.Parallel()

	number, err := entities.NewOrderNumber("2377225624")
	require.NoError(t, err)

	processedAt := time.Date(2020, time.December, 9, 16, 9, 57, 0, time.FixedZone("msk", 3*60*60))
	withdrawal, err := entities.NewWithdrawal(number, testUserID, amount(t, 50000), processedAt)
	require.NoError(t, err)

	created := newFixture(t)
	created.balance.EXPECT().Withdrawals(gomock.Any(), testUserID).Return([]*entities.Withdrawal{withdrawal}, nil)

	resp := created.do(t, http.MethodGet, withdrawalsPath, "", http.NoBody)

	require.Equal(t, http.StatusOK, resp.Code)
	assert.Equal(t, jsonType, resp.Header().Get("Content-Type"))
	assert.JSONEq(t, `[{"order":"2377225624","sum":500,"processed_at":"2020-12-09T16:09:57+03:00"}]`,
		resp.Body.String())

	created.balance.EXPECT().Withdrawals(gomock.Any(), testUserID).Return(nil, nil)
	resp = created.do(t, http.MethodGet, withdrawalsPath, "", http.NoBody)
	assert.Equal(t, http.StatusNoContent, resp.Code)
	assert.Empty(t, resp.Body.String())

	created.balance.EXPECT().Withdrawals(gomock.Any(), testUserID).Return(nil, errors.New("database"))
	resp = created.do(t, http.MethodGet, withdrawalsPath, "", http.NoBody)
	assert.Equal(t, http.StatusInternalServerError, resp.Code)
}

func TestBalanceRoutesRequireUser(t *testing.T) {
	t.Parallel()

	created := newFixture(t)
	created.userID = 0

	assert.Equal(t, http.StatusUnauthorized, created.do(t, http.MethodGet, balancePath, "", http.NoBody).Code)
	assert.Equal(t, http.StatusUnauthorized, created.post(t, withdrawPath, jsonType, withdrawBody).Code)
	assert.Equal(t, http.StatusUnauthorized, created.do(t, http.MethodGet, withdrawalsPath, "", http.NoBody).Code)
}
