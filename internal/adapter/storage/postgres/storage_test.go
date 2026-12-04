package postgres_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/internal/adapter/storage/postgres"
	"github.com/parta4ok/yandex-gophermart/internal/cases"
	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/toolkit/config/mocks"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger/noop"
)

var _ cases.UserStorage = (*postgres.Storage)(nil)

func settings(t *testing.T, uri string) *mocks.MockDatabaseConfig {
	t.Helper()

	config := mocks.NewMockDatabaseConfig(gomock.NewController(t))
	config.EXPECT().DatabaseURI().Return(uri).AnyTimes()

	return config
}

func TestNewStorageRequiresDependencies(t *testing.T) {
	t.Parallel()

	_, err := postgres.NewStorage(nil, noop.NewLogger())
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = postgres.NewStorage(settings(t, "postgres://localhost/db"), nil)
	require.ErrorIs(t, err, entities.ErrInvalidParam)
}

func TestStorageStartFailsWithoutDatabase(t *testing.T) {
	t.Parallel()

	for _, uri := range []string{"not a database uri", "postgres://user:secret@127.0.0.1:1/db?connect_timeout=1"} {
		storage, err := postgres.NewStorage(settings(t, uri), noop.NewLogger())
		require.NoError(t, err)

		err = storage.Start(t.Context())

		require.Error(t, err)
		assert.NotContains(t, err.Error(), "secret")
		require.NoError(t, storage.Stop(t.Context()))
	}
}

func TestStorageRejectsCallsBeforeStart(t *testing.T) {
	t.Parallel()

	storage, err := postgres.NewStorage(settings(t, "postgres://localhost/db"), noop.NewLogger())
	require.NoError(t, err)

	user, err := entities.NewUser("user", "hash")
	require.NoError(t, err)

	require.Error(t, storage.CreateUser(t.Context(), user))
	require.ErrorIs(t, storage.CreateUser(t.Context(), nil), entities.ErrInvalidParam)

	_, err = storage.UserByLogin(t.Context(), "user")
	require.Error(t, err)
}
