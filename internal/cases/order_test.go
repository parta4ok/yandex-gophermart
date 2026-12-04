package cases_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/internal/cases"
	"github.com/parta4ok/yandex-gophermart/internal/cases/mocks"
	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

const orderNumber = "12345678903"

func newOrderService(t *testing.T) (*cases.OrderService, *mocks.MockOrderStorage) {
	t.Helper()

	storage := mocks.NewMockOrderStorage(gomock.NewController(t))

	service, err := cases.NewOrderService(storage)
	require.NoError(t, err)

	return service, storage
}

func TestNewOrderServiceRequiresStorage(t *testing.T) {
	t.Parallel()

	_, err := cases.NewOrderService(nil)

	require.ErrorIs(t, err, entities.ErrInvalidParam)
}

func TestOrderServiceUpload(t *testing.T) {
	t.Parallel()

	service, storage := newOrderService(t)
	startedAt := time.Now()

	storage.EXPECT().AddOrder(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, order *entities.Order) error {
			assert.Equal(t, orderNumber, order.Number().String())
			assert.Equal(t, userID, order.UserID())
			assert.Equal(t, entities.OrderStatusNew, order.Status())
			assert.WithinRange(t, order.UploadedAt(), startedAt, time.Now())

			return nil
		})

	require.NoError(t, service.Upload(t.Context(), userID, orderNumber))
}

func TestOrderServiceUploadRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	service, _ := newOrderService(t)

	require.ErrorIs(t, service.Upload(t.Context(), userID, "12345678904"), entities.ErrInvalidOrderNumber)
	require.ErrorIs(t, service.Upload(t.Context(), userID, ""), entities.ErrInvalidOrderNumber)
	require.ErrorIs(t, service.Upload(t.Context(), 0, orderNumber), entities.ErrInvalidParam)
}

func TestOrderServiceUploadStorageErrors(t *testing.T) {
	t.Parallel()

	for _, storageErr := range []error{entities.ErrAlreadyExists, entities.ErrConflict, errBroken} {
		t.Run(storageErr.Error(), func(t *testing.T) {
			t.Parallel()

			service, storage := newOrderService(t)
			storage.EXPECT().AddOrder(gomock.Any(), gomock.Any()).Return(storageErr)

			require.ErrorIs(t, service.Upload(t.Context(), userID, orderNumber), storageErr)
		})
	}
}

func TestOrderServiceList(t *testing.T) {
	t.Parallel()

	service, storage := newOrderService(t)

	number, err := entities.NewOrderNumber(orderNumber)
	require.NoError(t, err)

	order, err := entities.NewOrder(number, userID, time.Now())
	require.NoError(t, err)

	storage.EXPECT().OrdersByUser(gomock.Any(), userID).Return([]*entities.Order{order}, nil)

	orders, err := service.List(t.Context(), userID)
	require.NoError(t, err)
	assert.Equal(t, []*entities.Order{order}, orders)

	storage.EXPECT().OrdersByUser(gomock.Any(), userID).Return(nil, nil)

	orders, err = service.List(t.Context(), userID)
	require.NoError(t, err)
	assert.Empty(t, orders)

	storage.EXPECT().OrdersByUser(gomock.Any(), userID).Return(nil, errBroken)

	_, err = service.List(t.Context(), userID)
	require.ErrorIs(t, err, errBroken)
}
