//go:build integration

package postgres_test

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/internal/adapter/storage/postgres"
	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

const countWithdrawalsQuery = "SELECT count(*) FROM withdrawals"

// fundedUser создаёт пользователя с указанным числом доступных сотых долей.
func fundedUser(t *testing.T, temporary database, storage *postgres.Storage, login string, kopecks int64) int64 {
	t.Helper()

	userID := createUser(t, storage, login)
	temporary.exec(t, "UPDATE balances SET current = $2 WHERE user_id = $1", userID, kopecks)

	return userID
}

func newWithdrawal(t *testing.T, value string, userID, kopecks int64, at time.Time) *entities.Withdrawal {
	t.Helper()

	number, err := entities.NewOrderNumber(value)
	require.NoError(t, err)

	withdrawal, err := entities.NewWithdrawal(number, userID, money(t, kopecks), at)
	require.NoError(t, err)

	return withdrawal
}

func assertBalance(t *testing.T, storage *postgres.Storage, userID, current, withdrawn int64) {
	t.Helper()

	balance, err := storage.Balance(t.Context(), userID)
	require.NoError(t, err)
	assert.Equal(t, current, balance.Current().Kopecks(), "current")
	assert.Equal(t, withdrawn, balance.Withdrawn().Kopecks(), "withdrawn")
}

func TestWithdraw(t *testing.T) {
	t.Parallel()

	temporary := newDatabase(t)
	storage := temporary.start(t)
	userID := fundedUser(t, temporary, storage, "user", 72998)
	assertBalance(t, storage, userID, 72998, 0)

	require.NoError(t, storage.Withdraw(t.Context(), newWithdrawal(t, firstNumber, userID, 2998, uploadTime)))
	require.NoError(t, storage.Withdraw(t.Context(),
		newWithdrawal(t, secondNumber, userID, 70000, uploadTime.Add(time.Hour))))

	assertBalance(t, storage, userID, 0, 72998)

	withdrawals, err := storage.WithdrawalsByUser(t.Context(), userID)
	require.NoError(t, err)
	require.Len(t, withdrawals, 2)
	assert.Equal(t, secondNumber, withdrawals[0].Number().String())
	assert.Equal(t, firstNumber, withdrawals[1].Number().String())
	assert.Equal(t, money(t, 2998), withdrawals[1].Sum())
	assert.True(t, uploadTime.Equal(withdrawals[1].ProcessedAt()))
}

func TestWithdrawWithInsufficientFunds(t *testing.T) {
	t.Parallel()

	temporary := newDatabase(t)
	storage := temporary.start(t)
	userID := fundedUser(t, temporary, storage, "user", 100)

	err := storage.Withdraw(t.Context(), newWithdrawal(t, firstNumber, userID, 101, uploadTime))

	require.ErrorIs(t, err, entities.ErrInsufficientFunds)
	assertBalance(t, storage, userID, 100, 0)
	assert.Zero(t, temporary.count(t, countWithdrawalsQuery), "the withdrawal is rolled back")
}

func TestWithdrawToUsedNumber(t *testing.T) {
	t.Parallel()

	temporary := newDatabase(t)
	storage := temporary.start(t)
	userID := fundedUser(t, temporary, storage, "user", 100)
	other := fundedUser(t, temporary, storage, "other", 100)
	require.NoError(t, storage.Withdraw(t.Context(), newWithdrawal(t, firstNumber, userID, 100, uploadTime)))

	// Повтор отклоняется, даже если баллов уже не хватает.
	require.ErrorIs(t, storage.Withdraw(t.Context(), newWithdrawal(t, firstNumber, userID, 100, uploadTime)),
		entities.ErrInvalidOrderNumber)
	require.ErrorIs(t, storage.Withdraw(t.Context(), newWithdrawal(t, firstNumber, other, 1, uploadTime)),
		entities.ErrInvalidOrderNumber)
	assertBalance(t, storage, userID, 0, 100)
	assertBalance(t, storage, other, 100, 0)
}

func TestWithdrawConcurrently(t *testing.T) {
	t.Parallel()

	const attempts = 20

	temporary := newDatabase(t)
	storage := temporary.start(t)
	userID := fundedUser(t, temporary, storage, "user", 500)
	withdrawals := make([]*entities.Withdrawal, attempts)

	for index := range attempts {
		withdrawals[index] = newWithdrawal(t, strings.Repeat("0", index)+firstNumber, userID, 100, uploadTime)
	}

	results := make([]error, attempts)

	var group sync.WaitGroup

	for index := range attempts {
		group.Go(func() { results[index] = storage.Withdraw(t.Context(), withdrawals[index]) })
	}

	group.Wait()

	succeeded := 0

	for _, err := range results {
		if err == nil {
			succeeded++

			continue
		}

		assert.True(t, errors.Is(err, entities.ErrInsufficientFunds), "unexpected error: %v", err)
	}

	assert.Equal(t, 5, succeeded)
	assertBalance(t, storage, userID, 0, 500)
	assert.Equal(t, int64(5), temporary.count(t, countWithdrawalsQuery))
}

func TestUserWithoutWithdrawals(t *testing.T) {
	t.Parallel()

	storage := newDatabase(t).start(t)
	userID := createUser(t, storage, "user")

	withdrawals, err := storage.WithdrawalsByUser(t.Context(), userID)
	require.NoError(t, err)
	assert.Empty(t, withdrawals)
	assertBalance(t, storage, userID, 0, 0)

	_, err = storage.Balance(t.Context(), userID+1)
	require.Error(t, err)
	assert.NotErrorIs(t, err, entities.ErrNotFound)
}
