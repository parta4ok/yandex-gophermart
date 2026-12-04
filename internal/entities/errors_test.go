package entities_test

import (
	"testing"
	"time"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

func TestSentinelErrorsSurviveWrapping(t *testing.T) {
	t.Parallel()

	sentinels := map[string]error{
		"already exists":       entities.ErrAlreadyExists,
		"invalid parameter":    entities.ErrInvalidParam,
		"unauthorized":         entities.ErrUnauthorized,
		"insufficient funds":   entities.ErrInsufficientFunds,
		"not found":            entities.ErrNotFound,
		"conflict":             entities.ErrConflict,
		"invalid order number": entities.ErrInvalidOrderNumber,
	}

	for name, sentinel := range sentinels {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			wrapped := errors.Wrap(errors.Wrap(sentinel, "storage"), "use case")

			require.ErrorIs(t, wrapped, sentinel)
			assert.Contains(t, wrapped.Error(), name)

			for otherName, other := range sentinels {
				if otherName != name {
					assert.NotErrorIs(t, wrapped, other)
				}
			}
		})
	}
}

func TestRateLimitErrorSurvivesWrapping(t *testing.T) {
	t.Parallel()

	wrapped := errors.Wrap(entities.NewRateLimitError(time.Minute), "accrual request")

	var rateLimit *entities.RateLimitError
	require.ErrorAs(t, wrapped, &rateLimit)
	assert.Equal(t, time.Minute, rateLimit.RetryAfter())
	assert.Contains(t, wrapped.Error(), "retry after 1m0s")
}
