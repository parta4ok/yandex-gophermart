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

const (
	firstNumber  = "12345678903"
	secondNumber = "9278923470"
	thirdNumber  = "346436439"

	currentQuery = "SELECT current FROM balances WHERE user_id = $1"
)

var uploadTime = time.Date(2026, time.December, 4, 12, 0, 0, 0, time.UTC)

func createUser(t *testing.T, storage *postgres.Storage, login string) int64 {
	t.Helper()

	user := newUser(t, login)
	require.NoError(t, storage.CreateUser(t.Context(), user))

	return user.ID()
}

func newOrder(t *testing.T, value string, userID int64, uploadedAt time.Time) *entities.Order {
	t.Helper()

	number, err := entities.NewOrderNumber(value)
	require.NoError(t, err)

	order, err := entities.NewOrder(number, userID, uploadedAt)
	require.NoError(t, err)

	return order
}

func addOrder(t *testing.T, storage *postgres.Storage, value string, userID int64) *entities.Order {
	t.Helper()

	order := newOrder(t, value, userID, uploadTime)
	require.NoError(t, storage.AddOrder(t.Context(), order))

	return order
}

func money(t *testing.T, kopecks int64) entities.Money {
	t.Helper()

	value, err := entities.NewMoney(kopecks)
	require.NoError(t, err)

	return value
}

func numbers(orders []*entities.Order) []string {
	result := make([]string, 0, len(orders))
	for _, order := range orders {
		result = append(result, order.Number().String())
	}

	return result
}

func TestOrdersAreListedFromNewestToOldest(t *testing.T) {
	t.Parallel()

	storage := newDatabase(t).start(t)
	owner := createUser(t, storage, "owner")
	other := createUser(t, storage, "other")
	long := strings.Repeat("0", 244) + firstNumber

	require.NoError(t, storage.AddOrder(t.Context(), newOrder(t, secondNumber, owner, uploadTime)))
	require.NoError(t, storage.AddOrder(t.Context(), newOrder(t, long, owner, uploadTime.Add(time.Hour))))
	require.NoError(t, storage.AddOrder(t.Context(), newOrder(t, thirdNumber, owner, uploadTime.Add(-time.Hour))))
	require.NoError(t, storage.AddOrder(t.Context(), newOrder(t, firstNumber, other, uploadTime)))

	orders, err := storage.OrdersByUser(t.Context(), owner)

	require.NoError(t, err)
	assert.Equal(t, []string{long, secondNumber, thirdNumber}, numbers(orders))
	assert.Equal(t, entities.OrderStatusNew, orders[0].Status())
	assert.True(t, orders[0].Accrual().IsZero())
	assert.True(t, uploadTime.Add(time.Hour).Equal(orders[0].UploadedAt()))
}

func TestUserWithoutOrders(t *testing.T) {
	t.Parallel()

	storage := newDatabase(t).start(t)

	orders, err := storage.OrdersByUser(t.Context(), createUser(t, storage, "user"))

	require.NoError(t, err)
	assert.Empty(t, orders)
}

func TestAddDuplicateOrder(t *testing.T) {
	t.Parallel()

	storage := newDatabase(t).start(t)
	owner := createUser(t, storage, "owner")
	other := createUser(t, storage, "other")
	addOrder(t, storage, firstNumber, owner)

	require.ErrorIs(t, storage.AddOrder(t.Context(), newOrder(t, firstNumber, owner, uploadTime)),
		entities.ErrAlreadyExists)
	require.ErrorIs(t, storage.AddOrder(t.Context(), newOrder(t, firstNumber, other, uploadTime)),
		entities.ErrConflict)
}

func TestAddOrderConcurrently(t *testing.T) {
	t.Parallel()

	const users = 10

	storage := newDatabase(t).start(t)
	orders := make([]*entities.Order, users)

	for index := range users {
		owner := createUser(t, storage, strings.Repeat("u", index+1))
		orders[index] = newOrder(t, firstNumber, owner, uploadTime)
	}

	results := make([]error, users)

	var group sync.WaitGroup

	for index := range users {
		group.Go(func() { results[index] = storage.AddOrder(t.Context(), orders[index]) })
	}

	group.Wait()

	accepted := 0

	for _, err := range results {
		if err == nil {
			accepted++

			continue
		}

		assert.True(t, errors.Is(err, entities.ErrConflict), "unexpected error: %v", err)
	}

	assert.Equal(t, 1, accepted)
}

func TestClaimPending(t *testing.T) {
	t.Parallel()

	temporary := newDatabase(t)
	storage := temporary.start(t)
	owner := createUser(t, storage, "owner")
	addOrder(t, storage, firstNumber, owner)
	addOrder(t, storage, secondNumber, owner)
	finished := addOrder(t, storage, thirdNumber, owner)
	require.NoError(t, finished.SetState(entities.OrderStatusInvalid, entities.Money{}))
	require.NoError(t, storage.SaveResult(t.Context(), finished))
	temporary.exec(t, "UPDATE orders SET next_check_at = now() - interval '1 hour' WHERE number = $1",
		secondNumber)

	claimed, err := storage.ClaimPending(t.Context(), 1, time.Hour)
	require.NoError(t, err)
	assert.Equal(t, []string{secondNumber}, numbers(claimed), "the longest waiting order goes first")

	claimed, err = storage.ClaimPending(t.Context(), 10, time.Hour)
	require.NoError(t, err)
	assert.Equal(t, []string{firstNumber}, numbers(claimed))

	claimed, err = storage.ClaimPending(t.Context(), 10, time.Hour)
	require.NoError(t, err)
	assert.Empty(t, claimed, "postponed and finished orders are not claimed")

	temporary.exec(t, "UPDATE orders SET next_check_at = now()")

	claimed, err = storage.ClaimPending(t.Context(), 10, time.Hour)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{firstNumber, secondNumber}, numbers(claimed))
}

func TestClaimPendingConcurrently(t *testing.T) {
	t.Parallel()

	const (
		pending = 40
		claims  = 10
		limit   = 3
	)

	temporary := newDatabase(t)
	storage := temporary.start(t)
	owner := createUser(t, storage, "owner")

	// Ведущие нули не меняют контрольную сумму и дают разные номера.
	for index := range pending {
		addOrder(t, storage, strings.Repeat("0", index)+firstNumber, owner)
	}

	results := make([][]*entities.Order, claims)

	var group sync.WaitGroup

	for index := range claims {
		group.Go(func() {
			claimed, err := storage.ClaimPending(t.Context(), limit, time.Hour)
			assert.NoError(t, err)

			results[index] = claimed
		})
	}

	group.Wait()

	seen := map[string]bool{}

	for _, claimed := range results {
		assert.LessOrEqual(t, len(claimed), limit)

		for _, number := range numbers(claimed) {
			assert.False(t, seen[number], "order %s is claimed twice", number)
			seen[number] = true
		}
	}

	assert.NotEmpty(t, seen)
}

func TestPostpone(t *testing.T) {
	t.Parallel()

	temporary := newDatabase(t)
	storage := temporary.start(t)
	owner := createUser(t, storage, "owner")
	order := addOrder(t, storage, firstNumber, owner)

	claimed, err := storage.ClaimPending(t.Context(), 1, time.Hour)
	require.NoError(t, err)
	require.Len(t, claimed, 1)

	require.NoError(t, storage.Postpone(t.Context(), order.Number(), time.Microsecond))

	claimed, err = storage.ClaimPending(t.Context(), 1, time.Hour)
	require.NoError(t, err)
	assert.Len(t, claimed, 1, "the lease is replaced by the shorter delay")

	require.NoError(t, storage.Postpone(t.Context(), order.Number(), time.Hour))

	claimed, err = storage.ClaimPending(t.Context(), 1, time.Hour)
	require.NoError(t, err)
	assert.Empty(t, claimed)

	require.NoError(t, order.SetState(entities.OrderStatusInvalid, entities.Money{}))
	require.NoError(t, storage.SaveResult(t.Context(), order))

	const postponedQuery = "SELECT count(*) FROM orders WHERE next_check_at > now() + interval '30 minutes'"

	before := temporary.count(t, postponedQuery)
	require.NoError(t, storage.Postpone(t.Context(), order.Number(), time.Microsecond))
	assert.Equal(t, before, temporary.count(t, postponedQuery), "a finished order is not changed")
}

func TestSaveResultCreditsBalanceOnce(t *testing.T) {
	t.Parallel()

	const attempts = 20

	temporary := newDatabase(t)
	storage := temporary.start(t)
	owner := createUser(t, storage, "owner")
	order := addOrder(t, storage, firstNumber, owner)
	require.NoError(t, order.SetState(entities.OrderStatusProcessed, money(t, 72998)))

	var group sync.WaitGroup

	for range attempts {
		group.Go(func() { assert.NoError(t, storage.SaveResult(t.Context(), order)) })
	}

	group.Wait()

	assert.Equal(t, int64(72998), temporary.count(t, currentQuery, owner))

	orders, err := storage.OrdersByUser(t.Context(), owner)
	require.NoError(t, err)
	require.Len(t, orders, 1)
	assert.Equal(t, entities.OrderStatusProcessed, orders[0].Status())
	assert.Equal(t, money(t, 72998), orders[0].Accrual())
}

func TestSaveResultKeepsFinishedOrder(t *testing.T) {
	t.Parallel()

	temporary := newDatabase(t)
	storage := temporary.start(t)
	owner := createUser(t, storage, "owner")
	invalid := addOrder(t, storage, firstNumber, owner)
	require.NoError(t, invalid.SetState(entities.OrderStatusInvalid, entities.Money{}))
	require.NoError(t, storage.SaveResult(t.Context(), invalid))

	processed := newOrder(t, firstNumber, owner, uploadTime)
	require.NoError(t, processed.SetState(entities.OrderStatusProcessed, money(t, 100)))
	require.NoError(t, storage.SaveResult(t.Context(), processed))

	orders, err := storage.OrdersByUser(t.Context(), owner)
	require.NoError(t, err)
	require.Len(t, orders, 1)
	assert.Equal(t, entities.OrderStatusInvalid, orders[0].Status())
	assert.Zero(t, temporary.count(t, currentQuery, owner))
}

func TestSaveResultWithoutReward(t *testing.T) {
	t.Parallel()

	temporary := newDatabase(t)
	storage := temporary.start(t)
	owner := createUser(t, storage, "owner")
	order := addOrder(t, storage, firstNumber, owner)
	require.NoError(t, order.SetState(entities.OrderStatusProcessed, entities.Money{}))

	require.NoError(t, storage.SaveResult(t.Context(), order))

	assert.Zero(t, temporary.count(t, currentQuery, owner))
	assert.Equal(t, int64(1), temporary.count(t, "SELECT count(*) FROM orders WHERE status = 'PROCESSED'"))
}

func TestSaveResultRollsBackWithoutCredit(t *testing.T) {
	t.Parallel()

	temporary := newDatabase(t)
	storage := temporary.start(t)
	owner := createUser(t, storage, "owner")
	order := addOrder(t, storage, firstNumber, owner)
	require.NoError(t, order.SetState(entities.OrderStatusProcessed, money(t, 100)))
	temporary.exec(t, `CREATE FUNCTION reject() RETURNS trigger LANGUAGE plpgsql
		AS $$ BEGIN RAISE EXCEPTION 'rejected'; END $$;
		CREATE TRIGGER reject BEFORE UPDATE ON balances FOR EACH ROW EXECUTE FUNCTION reject()`)

	require.Error(t, storage.SaveResult(t.Context(), order))

	assert.Equal(t, int64(1), temporary.count(t, "SELECT count(*) FROM orders WHERE status = 'NEW'"))
}
