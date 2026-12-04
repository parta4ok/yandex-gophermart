//go:build integration

package postgres_test

import (
	"sync"
	"testing"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

const (
	countUsersQuery    = "SELECT count(*) FROM users"
	countBalancesQuery = "SELECT count(*) FROM balances WHERE current = 0 AND withdrawn = 0"
)

func newUser(t *testing.T, login string) *entities.User {
	t.Helper()

	user, err := entities.NewUser(login, "hash of "+login)
	require.NoError(t, err)

	return user
}

func TestCreateUser(t *testing.T) {
	t.Parallel()

	temporary := newDatabase(t)
	storage := temporary.start(t)
	user := newUser(t, "user")

	require.NoError(t, storage.CreateUser(t.Context(), user))
	assert.Positive(t, user.ID())
	assert.Equal(t, int64(1), temporary.count(t, countBalancesQuery))

	found, err := storage.UserByLogin(t.Context(), "user")
	require.NoError(t, err)
	assert.Equal(t, user, found)
}

func TestCreateUserWithTakenLogin(t *testing.T) {
	t.Parallel()

	temporary := newDatabase(t)
	storage := temporary.start(t)
	require.NoError(t, storage.CreateUser(t.Context(), newUser(t, "user")))

	duplicate := newUser(t, "user")

	require.ErrorIs(t, storage.CreateUser(t.Context(), duplicate), entities.ErrConflict)
	assert.Zero(t, duplicate.ID())
	require.NoError(t, storage.CreateUser(t.Context(), newUser(t, "User")))
	assert.Equal(t, int64(2), temporary.count(t, countUsersQuery))
}

func TestCreateUserConcurrently(t *testing.T) {
	t.Parallel()

	const attempts = 20

	temporary := newDatabase(t)
	storage := temporary.start(t)
	results := make([]error, attempts)

	var group sync.WaitGroup

	for index := range attempts {
		user := newUser(t, "user")

		group.Go(func() {
			results[index] = storage.CreateUser(t.Context(), user)
		})
	}

	group.Wait()

	created := 0

	for _, err := range results {
		if err == nil {
			created++

			continue
		}

		assert.True(t, errors.Is(err, entities.ErrConflict), "unexpected error: %v", err)
	}

	assert.Equal(t, 1, created)
	assert.Equal(t, int64(1), temporary.count(t, countUsersQuery))
	assert.Equal(t, int64(1), temporary.count(t, countBalancesQuery))
}

func TestCreateUserRollsBackWithoutBalance(t *testing.T) {
	t.Parallel()

	temporary := newDatabase(t)
	storage := temporary.start(t)
	temporary.exec(t, `CREATE FUNCTION reject() RETURNS trigger LANGUAGE plpgsql
		AS $$ BEGIN RAISE EXCEPTION 'rejected'; END $$;
		CREATE TRIGGER reject BEFORE INSERT ON balances FOR EACH ROW EXECUTE FUNCTION reject()`)

	user := newUser(t, "user")

	require.Error(t, storage.CreateUser(t.Context(), user))
	assert.Zero(t, user.ID())
	assert.Zero(t, temporary.count(t, countUsersQuery))
}

func TestUserByUnknownLogin(t *testing.T) {
	t.Parallel()

	storage := newDatabase(t).start(t)

	_, err := storage.UserByLogin(t.Context(), "unknown")

	require.ErrorIs(t, err, entities.ErrNotFound)
}
