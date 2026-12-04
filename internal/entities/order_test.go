package entities_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

const (
	testNumber  = "12345678903"
	otherNumber = "9278923470"
)

func TestNewOrder(t *testing.T) {
	t.Parallel()

	number, err := entities.NewOrderNumber(testNumber)
	require.NoError(t, err)

	uploadedAt := time.Date(2026, time.December, 4, 12, 0, 0, 0, time.UTC)

	order, err := entities.NewOrder(number, 1, uploadedAt)
	require.NoError(t, err)
	assert.Equal(t, number, order.Number())
	assert.Equal(t, int64(1), order.UserID())
	assert.Equal(t, entities.OrderStatusNew, order.Status())
	assert.True(t, order.Accrual().IsZero())
	assert.Equal(t, uploadedAt, order.UploadedAt())

	_, err = entities.NewOrder(entities.OrderNumber{}, 1, uploadedAt)
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = entities.NewOrder(number, 0, uploadedAt)
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = entities.NewOrder(number, 1, time.Time{})
	require.ErrorIs(t, err, entities.ErrInvalidParam)
}

func TestOrderApply(t *testing.T) {
	t.Parallel()

	reward, err := entities.NewMoney(50000)
	require.NoError(t, err)

	tests := []struct {
		from        entities.OrderStatus
		result      entities.AccrualStatus
		want        entities.OrderStatus
		wantChanged bool
		wantErr     error
	}{
		{from: entities.OrderStatusNew, result: entities.AccrualStatusRegistered,
			want: entities.OrderStatusProcessing, wantChanged: true},
		{from: entities.OrderStatusNew, result: entities.AccrualStatusProcessing,
			want: entities.OrderStatusProcessing, wantChanged: true},
		{from: entities.OrderStatusNew, result: entities.AccrualStatusInvalid,
			want: entities.OrderStatusInvalid, wantChanged: true},
		{from: entities.OrderStatusNew, result: entities.AccrualStatusProcessed,
			want: entities.OrderStatusProcessed, wantChanged: true},
		{from: entities.OrderStatusProcessing, result: entities.AccrualStatusRegistered,
			want: entities.OrderStatusProcessing},
		{from: entities.OrderStatusProcessing, result: entities.AccrualStatusProcessing,
			want: entities.OrderStatusProcessing},
		{from: entities.OrderStatusProcessing, result: entities.AccrualStatusInvalid,
			want: entities.OrderStatusInvalid, wantChanged: true},
		{from: entities.OrderStatusProcessing, result: entities.AccrualStatusProcessed,
			want: entities.OrderStatusProcessed, wantChanged: true},
		{from: entities.OrderStatusInvalid, result: entities.AccrualStatusRegistered,
			want: entities.OrderStatusInvalid, wantErr: entities.ErrConflict},
		{from: entities.OrderStatusInvalid, result: entities.AccrualStatusProcessing,
			want: entities.OrderStatusInvalid, wantErr: entities.ErrConflict},
		{from: entities.OrderStatusInvalid, result: entities.AccrualStatusInvalid,
			want: entities.OrderStatusInvalid, wantErr: entities.ErrConflict},
		{from: entities.OrderStatusInvalid, result: entities.AccrualStatusProcessed,
			want: entities.OrderStatusInvalid, wantErr: entities.ErrConflict},
		{from: entities.OrderStatusProcessed, result: entities.AccrualStatusRegistered,
			want: entities.OrderStatusProcessed, wantErr: entities.ErrConflict},
		{from: entities.OrderStatusProcessed, result: entities.AccrualStatusProcessing,
			want: entities.OrderStatusProcessed, wantErr: entities.ErrConflict},
		{from: entities.OrderStatusProcessed, result: entities.AccrualStatusInvalid,
			want: entities.OrderStatusProcessed, wantErr: entities.ErrConflict},
		{from: entities.OrderStatusProcessed, result: entities.AccrualStatusProcessed,
			want: entities.OrderStatusProcessed, wantErr: entities.ErrConflict},
	}

	for _, test := range tests {
		t.Run(string(test.from)+" gets "+string(test.result), func(t *testing.T) {
			t.Parallel()

			number, err := entities.NewOrderNumber(testNumber)
			require.NoError(t, err)

			order, err := entities.NewOrder(number, 1, time.Now())
			require.NoError(t, err)
			require.NoError(t, order.SetState(test.from, entities.Money{}))

			accrual := entities.Money{}
			if test.result == entities.AccrualStatusProcessed {
				accrual = reward
			}

			result, err := entities.NewAccrualResult(number, test.result, accrual)
			require.NoError(t, err)

			changed, err := order.Apply(result)

			assert.Equal(t, test.want, order.Status())
			assert.Equal(t, test.wantChanged, changed)

			if test.wantErr != nil {
				require.ErrorIs(t, err, test.wantErr)
				assert.True(t, order.Accrual().IsZero())

				return
			}

			require.NoError(t, err)
			assert.Equal(t, accrual, order.Accrual())
		})
	}
}

func TestOrderApplyRejectsForeignResult(t *testing.T) {
	t.Parallel()

	number, err := entities.NewOrderNumber(testNumber)
	require.NoError(t, err)

	foreign, err := entities.NewOrderNumber(otherNumber)
	require.NoError(t, err)

	order, err := entities.NewOrder(number, 1, time.Now())
	require.NoError(t, err)

	result, err := entities.NewAccrualResult(foreign, entities.AccrualStatusProcessed, entities.Money{})
	require.NoError(t, err)

	for _, rejected := range []*entities.AccrualResult{nil, result, {}} {
		changed, applyErr := order.Apply(rejected)

		require.ErrorIs(t, applyErr, entities.ErrInvalidParam)
		assert.False(t, changed)
		assert.Equal(t, entities.OrderStatusNew, order.Status())
	}
}

func TestOrderSetStateRejectsInvalidState(t *testing.T) {
	t.Parallel()

	number, err := entities.NewOrderNumber(testNumber)
	require.NoError(t, err)

	order, err := entities.NewOrder(number, 1, time.Now())
	require.NoError(t, err)

	reward, err := entities.NewMoney(1)
	require.NoError(t, err)

	require.ErrorIs(t, order.SetState("UNKNOWN", entities.Money{}), entities.ErrInvalidParam)
	require.ErrorIs(t, order.SetState(entities.OrderStatusProcessing, reward), entities.ErrInvalidParam)
	assert.Equal(t, entities.OrderStatusNew, order.Status())

	require.NoError(t, order.SetState(entities.OrderStatusProcessed, reward))
	assert.Equal(t, reward, order.Accrual())
}

func TestNewAccrualResult(t *testing.T) {
	t.Parallel()

	number, err := entities.NewOrderNumber(testNumber)
	require.NoError(t, err)

	reward, err := entities.NewMoney(1)
	require.NoError(t, err)

	result, err := entities.NewAccrualResult(number, entities.AccrualStatusProcessed, reward)
	require.NoError(t, err)
	assert.Equal(t, number, result.Number())
	assert.Equal(t, entities.AccrualStatusProcessed, result.Status())
	assert.Equal(t, reward, result.Accrual())

	_, err = entities.NewAccrualResult(entities.OrderNumber{}, entities.AccrualStatusProcessed, reward)
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = entities.NewAccrualResult(number, "UNKNOWN", entities.Money{})
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = entities.NewAccrualResult(number, entities.AccrualStatusInvalid, reward)
	require.ErrorIs(t, err, entities.ErrInvalidParam)
}
