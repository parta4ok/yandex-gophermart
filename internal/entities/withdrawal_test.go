package entities_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

func TestNewWithdrawal(t *testing.T) {
	t.Parallel()

	number, err := entities.NewOrderNumber(testNumber)
	require.NoError(t, err)

	sum, err := entities.NewMoney(75100)
	require.NoError(t, err)

	processedAt := time.Date(2026, time.December, 4, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		number      entities.OrderNumber
		userID      int64
		sum         entities.Money
		processedAt time.Time
		wantErr     bool
	}{
		{name: "valid", number: number, userID: 1, sum: sum, processedAt: processedAt},
		{name: "empty number", userID: 1, sum: sum, processedAt: processedAt, wantErr: true},
		{name: "zero user id", number: number, sum: sum, processedAt: processedAt, wantErr: true},
		{name: "negative user id", number: number, userID: -1, sum: sum, processedAt: processedAt, wantErr: true},
		{name: "zero sum", number: number, userID: 1, processedAt: processedAt, wantErr: true},
		{name: "empty time", number: number, userID: 1, sum: sum, wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			withdrawal, err := entities.NewWithdrawal(test.number, test.userID, test.sum, test.processedAt)

			if test.wantErr {
				require.ErrorIs(t, err, entities.ErrInvalidParam)
				assert.Nil(t, withdrawal)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, test.number, withdrawal.Number())
			assert.Equal(t, test.userID, withdrawal.UserID())
			assert.Equal(t, test.sum, withdrawal.Sum())
			assert.Equal(t, test.processedAt, withdrawal.ProcessedAt())
		})
	}
}
