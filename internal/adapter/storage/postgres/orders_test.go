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

var (
	_ cases.OrderStorage   = (*postgres.Storage)(nil)
	_ cases.AccrualStorage = (*postgres.Storage)(nil)
)

func TestStorageRejectsOrderCallsBeforeStart(t *testing.T) {
	t.Parallel()

	storage, err := postgres.NewStorage(settings(t, "postgres://localhost/db"), noop.NewLogger())
	require.NoError(t, err)

	number, err := entities.NewOrderNumber("12345678903")
	require.NoError(t, err)

	order, err := entities.NewOrder(number, 1, time.Now())
	require.NoError(t, err)

	require.Error(t, storage.AddOrder(t.Context(), order))
	require.ErrorIs(t, storage.AddOrder(t.Context(), nil), entities.ErrInvalidParam)
	require.Error(t, storage.SaveResult(t.Context(), order))
	require.Error(t, storage.Postpone(t.Context(), number, time.Second))
	require.ErrorIs(t, storage.SaveResult(t.Context(), nil), entities.ErrInvalidParam)

	_, err = storage.OrdersByUser(t.Context(), 1)
	require.Error(t, err)

	_, err = storage.ClaimPending(t.Context(), 1, time.Second)
	require.Error(t, err)
}
