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

var _ cases.AccrualProcessor = (*cases.AccrualService)(nil)

type accrualFixture struct {
	storage *mocks.MockAccrualStorage
	client  *mocks.MockAccrualClient
	service *cases.AccrualService
}

func newAccrualFixture(t *testing.T) accrualFixture {
	t.Helper()

	controller := gomock.NewController(t)
	fixture := accrualFixture{
		storage: mocks.NewMockAccrualStorage(controller),
		client:  mocks.NewMockAccrualClient(controller),
	}

	service, err := cases.NewAccrualService(fixture.storage, fixture.client)
	require.NoError(t, err)

	fixture.service = service

	return fixture
}

func pendingOrder(t *testing.T, status entities.OrderStatus) *entities.Order {
	t.Helper()

	number, err := entities.NewOrderNumber(orderNumber)
	require.NoError(t, err)

	order, err := entities.NewOrder(number, userID, time.Now())
	require.NoError(t, err)
	require.NoError(t, order.SetState(status, entities.Money{}))

	return order
}

func accrualResult(t *testing.T, order *entities.Order, status entities.AccrualStatus) *entities.AccrualResult {
	t.Helper()

	accrual := entities.Money{}
	if status == entities.AccrualStatusProcessed {
		accrual = newSum(t)
	}

	result, err := entities.NewAccrualResult(order.Number(), status, accrual)
	require.NoError(t, err)

	return result
}

func TestNewAccrualServiceRequiresDependencies(t *testing.T) {
	t.Parallel()

	controller := gomock.NewController(t)

	_, err := cases.NewAccrualService(nil, mocks.NewMockAccrualClient(controller))
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = cases.NewAccrualService(mocks.NewMockAccrualStorage(controller), nil)
	require.ErrorIs(t, err, entities.ErrInvalidParam)
}

func TestAccrualServiceClaim(t *testing.T) {
	t.Parallel()

	fixture := newAccrualFixture(t)
	orders := []*entities.Order{pendingOrder(t, entities.OrderStatusNew)}

	fixture.storage.EXPECT().ClaimPending(gomock.Any(), 32, time.Second).Return(orders, nil)

	claimed, err := fixture.service.Claim(t.Context(), 32, time.Second)
	require.NoError(t, err)
	assert.Equal(t, orders, claimed)

	fixture.storage.EXPECT().ClaimPending(gomock.Any(), 32, time.Second).Return(nil, errBroken)

	_, err = fixture.service.Claim(t.Context(), 32, time.Second)
	require.ErrorIs(t, err, errBroken)

	_, err = fixture.service.Claim(t.Context(), 0, time.Second)
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = fixture.service.Claim(t.Context(), 1, 0)
	require.ErrorIs(t, err, entities.ErrInvalidParam)
}

func TestAccrualServiceProcessSavesChanges(t *testing.T) {
	t.Parallel()

	tests := []struct {
		result entities.AccrualStatus
		want   entities.OrderStatus
	}{
		{result: entities.AccrualStatusRegistered, want: entities.OrderStatusProcessing},
		{result: entities.AccrualStatusProcessing, want: entities.OrderStatusProcessing},
		{result: entities.AccrualStatusInvalid, want: entities.OrderStatusInvalid},
		{result: entities.AccrualStatusProcessed, want: entities.OrderStatusProcessed},
	}

	for _, test := range tests {
		t.Run(string(test.result), func(t *testing.T) {
			t.Parallel()

			fixture := newAccrualFixture(t)
			order := pendingOrder(t, entities.OrderStatusNew)
			result := accrualResult(t, order, test.result)

			fixture.client.EXPECT().OrderAccrual(gomock.Any(), order.Number()).Return(result, nil)
			fixture.storage.EXPECT().SaveResult(gomock.Any(), order).DoAndReturn(
				func(_ context.Context, saved *entities.Order) error {
					assert.Equal(t, test.want, saved.Status())
					assert.Equal(t, result.Accrual(), saved.Accrual())

					return nil
				})

			require.NoError(t, fixture.service.Process(t.Context(), order))
		})
	}
}

func TestAccrualServiceProcessSkipsUnchangedOrder(t *testing.T) {
	t.Parallel()

	fixture := newAccrualFixture(t)
	order := pendingOrder(t, entities.OrderStatusProcessing)

	fixture.client.EXPECT().OrderAccrual(gomock.Any(), order.Number()).
		Return(accrualResult(t, order, entities.AccrualStatusRegistered), nil)

	require.NoError(t, fixture.service.Process(t.Context(), order))
}

func TestAccrualServiceProcessClientErrors(t *testing.T) {
	t.Parallel()

	for _, clientErr := range []error{entities.ErrNotFound, entities.NewRateLimitError(time.Minute), errBroken} {
		t.Run(clientErr.Error(), func(t *testing.T) {
			t.Parallel()

			fixture := newAccrualFixture(t)
			order := pendingOrder(t, entities.OrderStatusNew)

			fixture.client.EXPECT().OrderAccrual(gomock.Any(), order.Number()).Return(nil, clientErr)

			err := fixture.service.Process(t.Context(), order)

			require.ErrorIs(t, err, clientErr)
			assert.Equal(t, entities.OrderStatusNew, order.Status())
		})
	}
}

func TestAccrualServiceProcessFailures(t *testing.T) {
	t.Parallel()

	fixture := newAccrualFixture(t)

	require.ErrorIs(t, fixture.service.Process(t.Context(), nil), entities.ErrInvalidParam)

	order := pendingOrder(t, entities.OrderStatusNew)
	fixture.client.EXPECT().OrderAccrual(gomock.Any(), order.Number()).Return(nil, nil)
	require.ErrorIs(t, fixture.service.Process(t.Context(), order), entities.ErrInvalidParam)

	finished := pendingOrder(t, entities.OrderStatusInvalid)
	fixture.client.EXPECT().OrderAccrual(gomock.Any(), finished.Number()).
		Return(accrualResult(t, finished, entities.AccrualStatusProcessed), nil)
	require.ErrorIs(t, fixture.service.Process(t.Context(), finished), entities.ErrConflict)

	fixture.client.EXPECT().OrderAccrual(gomock.Any(), order.Number()).
		Return(accrualResult(t, order, entities.AccrualStatusProcessed), nil)
	fixture.storage.EXPECT().SaveResult(gomock.Any(), order).Return(errBroken)
	require.ErrorIs(t, fixture.service.Process(t.Context(), order), errBroken)
}

func TestAccrualServicePostpone(t *testing.T) {
	t.Parallel()

	fixture := newAccrualFixture(t)
	order := pendingOrder(t, entities.OrderStatusNew)

	fixture.storage.EXPECT().Postpone(gomock.Any(), order.Number(), time.Second).Return(nil)
	require.NoError(t, fixture.service.Postpone(t.Context(), order, time.Second))

	fixture.storage.EXPECT().Postpone(gomock.Any(), order.Number(), time.Second).Return(errBroken)
	require.ErrorIs(t, fixture.service.Postpone(t.Context(), order, time.Second), errBroken)

	require.ErrorIs(t, fixture.service.Postpone(t.Context(), nil, time.Second), entities.ErrInvalidParam)
	require.ErrorIs(t, fixture.service.Postpone(t.Context(), order, 0), entities.ErrInvalidParam)
}
