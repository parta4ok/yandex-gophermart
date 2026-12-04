package public_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

const (
	ordersPath = "/api/user/orders"
	textType   = "text/plain"
)

func TestUploadOrderStatuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		err    error
		status int
	}{
		{name: "accepted", status: http.StatusAccepted},
		{name: "already uploaded", err: entities.ErrAlreadyExists, status: http.StatusOK},
		{name: "uploaded by another user", err: entities.ErrConflict, status: http.StatusConflict},
		{name: "invalid number", err: entities.ErrInvalidOrderNumber, status: http.StatusUnprocessableEntity},
		{name: "failure", err: errors.New("database"), status: http.StatusInternalServerError},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			created := newFixture(t)
			created.orders.EXPECT().Upload(gomock.Any(), testUserID, "12345678903").Return(test.err)

			resp := created.post(t, ordersPath, textType+"; charset=utf-8", " 12345678903\n")

			assert.Equal(t, test.status, resp.Code)
		})
	}
}

func TestUploadOrderRejectsInvalidRequest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		contentType string
		body        string
	}{
		{name: "empty body", contentType: textType},
		{name: "blank body", contentType: textType, body: " \n"},
		{name: "wrong content type", contentType: jsonType, body: "12345678903"},
		{name: "no content type", body: "12345678903"},
		{name: "too large", contentType: textType, body: strings.Repeat("1", 1<<20+1)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			resp := newFixture(t).post(t, ordersPath, test.contentType, test.body)

			assert.Equal(t, http.StatusBadRequest, resp.Code)
		})
	}
}

func TestOrdersRequireUser(t *testing.T) {
	t.Parallel()

	created := newFixture(t)
	created.userID = 0

	assert.Equal(t, http.StatusUnauthorized, created.post(t, ordersPath, textType, "12345678903").Code)
	assert.Equal(t, http.StatusUnauthorized, created.do(t, http.MethodGet, ordersPath, "", http.NoBody).Code)
}

func listedOrder(t *testing.T, value string, status entities.OrderStatus, kopecks int64) *entities.Order {
	t.Helper()

	number, err := entities.NewOrderNumber(value)
	require.NoError(t, err)

	uploadedAt := time.Date(2020, time.December, 10, 15, 15, 45, 123456000, time.FixedZone("msk", 3*60*60))

	order, err := entities.NewOrder(number, testUserID, uploadedAt)
	require.NoError(t, err)

	accrual, err := entities.NewMoney(kopecks)
	require.NoError(t, err)
	require.NoError(t, order.SetState(status, accrual))

	return order
}

func TestListOrders(t *testing.T) {
	t.Parallel()

	created := newFixture(t)
	created.orders.EXPECT().List(gomock.Any(), testUserID).Return([]*entities.Order{
		listedOrder(t, "9278923470", entities.OrderStatusProcessed, 72998),
		listedOrder(t, "12345678903", entities.OrderStatusProcessing, 0),
		listedOrder(t, "346436439", entities.OrderStatusProcessed, 0),
	}, nil)

	resp := created.do(t, http.MethodGet, ordersPath, "", http.NoBody)

	require.Equal(t, http.StatusOK, resp.Code)
	assert.Equal(t, jsonType, resp.Header().Get("Content-Type"))
	assert.JSONEq(t, `[
		{"number":"9278923470","status":"PROCESSED","accrual":729.98,"uploaded_at":"2020-12-10T15:15:45+03:00"},
		{"number":"12345678903","status":"PROCESSING","uploaded_at":"2020-12-10T15:15:45+03:00"},
		{"number":"346436439","status":"PROCESSED","uploaded_at":"2020-12-10T15:15:45+03:00"}
	]`, resp.Body.String())
	assert.Contains(t, resp.Body.String(), `"accrual":729.98,`)
}

func TestListOrdersEmptyAndFailed(t *testing.T) {
	t.Parallel()

	created := newFixture(t)
	created.orders.EXPECT().List(gomock.Any(), testUserID).Return(nil, nil)

	resp := created.do(t, http.MethodGet, ordersPath, "", http.NoBody)
	assert.Equal(t, http.StatusNoContent, resp.Code)
	assert.Empty(t, resp.Body.String())

	created.orders.EXPECT().List(gomock.Any(), testUserID).Return(nil, errors.New("database"))

	resp = created.do(t, http.MethodGet, ordersPath, "", http.NoBody)
	assert.Equal(t, http.StatusInternalServerError, resp.Code)
}
