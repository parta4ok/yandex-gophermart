package postgres_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/internal/adapter/storage/postgres"
	"github.com/parta4ok/yandex-gophermart/internal/cases"
	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger/noop"
)

var _ cases.BalanceStorage = (*postgres.Storage)(nil)

func TestStorageRejectsBalanceCallsBeforeStart(t *testing.T) {
	t.Parallel()

	storage, err := postgres.NewStorage(settings(t, "postgres://localhost/db"), noop.NewLogger())
	require.NoError(t, err)

	number, err := entities.NewOrderNumber("12345678903")
	require.NoError(t, err)

	sum, err := entities.NewMoney(1)
	require.NoError(t, err)

	withdrawal, err := entities.NewWithdrawal(number, 1, sum, time.Now())
	require.NoError(t, err)

	require.Error(t, storage.Withdraw(t.Context(), withdrawal))
	require.ErrorIs(t, storage.Withdraw(t.Context(), nil), entities.ErrInvalidParam)

	_, err = storage.Balance(t.Context(), 1)
	require.Error(t, err)

	_, err = storage.WithdrawalsByUser(t.Context(), 1)
	require.Error(t, err)
}
