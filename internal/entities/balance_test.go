package entities_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

func TestNewBalance(t *testing.T) {
	t.Parallel()

	current, err := entities.NewMoney(70000)
	require.NoError(t, err)

	withdrawn, err := entities.NewMoney(2998)
	require.NoError(t, err)

	balance := entities.NewBalance(current, withdrawn)
	assert.Equal(t, current, balance.Current())
	assert.Equal(t, withdrawn, balance.Withdrawn())
}

func TestZeroBalanceHasNoPoints(t *testing.T) {
	t.Parallel()

	balance := &entities.Balance{}

	assert.True(t, balance.Current().IsZero())
	assert.True(t, balance.Withdrawn().IsZero())
}
