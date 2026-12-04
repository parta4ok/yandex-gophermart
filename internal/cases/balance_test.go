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

func newBalanceService(t *testing.T) (*cases.BalanceService, *mocks.MockBalanceStorage) {
	t.Helper()

	storage := mocks.NewMockBalanceStorage(gomock.NewController(t))

	service, err := cases.NewBalanceService(storage)
	require.NoError(t, err)

	return service, storage
}

func newSum(t *testing.T) entities.Money {
	t.Helper()

	sum, err := entities.NewMoney(75100)
	require.NoError(t, err)

	return sum
}

func TestNewBalanceServiceRequiresStorage(t *testing.T) {
	t.Parallel()

	_, err := cases.NewBalanceService(nil)

	require.ErrorIs(t, err, entities.ErrInvalidParam)
}

func TestBalanceServiceBalance(t *testing.T) {
	t.Parallel()

	service, storage := newBalanceService(t)
	want := entities.NewBalance(newSum(t), entities.Money{})

	storage.EXPECT().Balance(gomock.Any(), userID).Return(want, nil)

	balance, err := service.Balance(t.Context(), userID)
	require.NoError(t, err)
	assert.Equal(t, want, balance)

	storage.EXPECT().Balance(gomock.Any(), userID).Return(nil, errBroken)

	_, err = service.Balance(t.Context(), userID)
	require.ErrorIs(t, err, errBroken)
}

func TestBalanceServiceWithdraw(t *testing.T) {
	t.Parallel()

	service, storage := newBalanceService(t)
	sum := newSum(t)
	startedAt := time.Now()

	storage.EXPECT().Withdraw(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, withdrawal *entities.Withdrawal) error {
			assert.Equal(t, orderNumber, withdrawal.Number().String())
			assert.Equal(t, userID, withdrawal.UserID())
			assert.Equal(t, sum, withdrawal.Sum())
			assert.WithinRange(t, withdrawal.ProcessedAt(), startedAt, time.Now())

			return nil
		})

	require.NoError(t, service.Withdraw(t.Context(), userID, orderNumber, sum))
}

func TestBalanceServiceWithdrawRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	service, _ := newBalanceService(t)

	require.ErrorIs(t, service.Withdraw(t.Context(), userID, "12345678904", newSum(t)),
		entities.ErrInvalidOrderNumber)
	require.ErrorIs(t, service.Withdraw(t.Context(), userID, orderNumber, entities.Money{}),
		entities.ErrInvalidParam)
	require.ErrorIs(t, service.Withdraw(t.Context(), 0, orderNumber, newSum(t)),
		entities.ErrInvalidParam)
}

func TestBalanceServiceWithdrawStorageErrors(t *testing.T) {
	t.Parallel()

	for _, storageErr := range []error{entities.ErrInsufficientFunds, entities.ErrInvalidOrderNumber, errBroken} {
		t.Run(storageErr.Error(), func(t *testing.T) {
			t.Parallel()

			service, storage := newBalanceService(t)
			storage.EXPECT().Withdraw(gomock.Any(), gomock.Any()).Return(storageErr)

			require.ErrorIs(t, service.Withdraw(t.Context(), userID, orderNumber, newSum(t)), storageErr)
		})
	}
}

func TestBalanceServiceWithdrawals(t *testing.T) {
	t.Parallel()

	service, storage := newBalanceService(t)

	number, err := entities.NewOrderNumber(orderNumber)
	require.NoError(t, err)

	withdrawal, err := entities.NewWithdrawal(number, userID, newSum(t), time.Now())
	require.NoError(t, err)

	storage.EXPECT().WithdrawalsByUser(gomock.Any(), userID).Return([]*entities.Withdrawal{withdrawal}, nil)

	withdrawals, err := service.Withdrawals(t.Context(), userID)
	require.NoError(t, err)
	assert.Equal(t, []*entities.Withdrawal{withdrawal}, withdrawals)

	storage.EXPECT().WithdrawalsByUser(gomock.Any(), userID).Return(nil, errBroken)

	_, err = service.Withdrawals(t.Context(), userID)
	require.ErrorIs(t, err, errBroken)
}
