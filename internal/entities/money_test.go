package entities_test

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

func TestNewMoneyFromDecimal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		value   string
		kopecks int64
		wantErr bool
	}{
		{name: "two decimals", value: "729.98", kopecks: 72998},
		{name: "one decimal", value: "500.5", kopecks: 50050},
		{name: "integer", value: "751", kopecks: 75100},
		{name: "zero", value: "0", kopecks: 0},
		{name: "exponent", value: "1e3", kopecks: 100000},
		{name: "negative exponent", value: "5E-2", kopecks: 5},
		{name: "trailing zeros", value: "1.500", kopecks: 150},
		{name: "largest amount", value: "92233720368547758.07", kopecks: math.MaxInt64},
		{name: "overflow", value: "92233720368547758.08", wantErr: true},
		{name: "huge exponent", value: "1e999999999", wantErr: true},
		{name: "too long", value: strings.Repeat("1", 65), wantErr: true},
		{name: "negative", value: "-1", wantErr: true},
		{name: "extra decimals", value: "1.005", wantErr: true},
		{name: "empty", value: "", wantErr: true},
		{name: "fraction", value: "1/3", wantErr: true},
		{name: "hexadecimal", value: "0x10", wantErr: true},
		{name: "text", value: "ten", wantErr: true},
		{name: "spaces", value: " 1", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			money, err := entities.NewMoneyFromDecimal(test.value)

			if test.wantErr {
				require.ErrorIs(t, err, entities.ErrInvalidParam)
				assert.True(t, money.IsZero())

				return
			}

			require.NoError(t, err)
			assert.Equal(t, test.kopecks, money.Kopecks())
		})
	}
}

func TestNewRoundedMoney(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		value   string
		kopecks int64
		wantErr bool
	}{
		{name: "half goes up", value: "10.005", kopecks: 1001},
		{name: "below half goes down", value: "10.0049999", kopecks: 1000},
		{name: "above half goes up", value: "10.0050001", kopecks: 1001},
		{name: "binary float noise", value: "729.9800000000001", kopecks: 72998},
		{name: "exact value", value: "500", kopecks: 50000},
		{name: "negative", value: "-0.001", wantErr: true},
		{name: "overflow", value: "1e30", wantErr: true},
		{name: "text", value: "NaN", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			money, err := entities.NewRoundedMoney(test.value)

			if test.wantErr {
				require.ErrorIs(t, err, entities.ErrInvalidParam)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, test.kopecks, money.Kopecks())
		})
	}
}

func TestNewMoney(t *testing.T) {
	t.Parallel()

	_, err := entities.NewMoney(-1)
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	money, err := entities.NewMoney(1)
	require.NoError(t, err)
	assert.Equal(t, int64(1), money.Kopecks())
	assert.False(t, money.IsZero())
}

func TestMoneyArithmetic(t *testing.T) {
	t.Parallel()

	large, err := entities.NewMoney(math.MaxInt64)
	require.NoError(t, err)

	small, err := entities.NewMoney(1)
	require.NoError(t, err)

	_, err = large.Add(small)
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	sum, err := small.Add(small)
	require.NoError(t, err)
	assert.Equal(t, int64(2), sum.Kopecks())

	difference, err := sum.Sub(small)
	require.NoError(t, err)
	assert.Equal(t, small, difference)

	_, err = small.Sub(sum)
	require.ErrorIs(t, err, entities.ErrInsufficientFunds)
}

func TestMoneyJSON(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"0", "0.05", "0.5", "42", "500.5", "729.98", "92233720368547758.07"} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			var money entities.Money
			require.NoError(t, json.Unmarshal([]byte(value), &money))

			encoded, err := json.Marshal(money)
			require.NoError(t, err)
			assert.Equal(t, value, string(encoded))
		})
	}
}

func TestMoneyUnmarshalJSONRejectsOtherTypes(t *testing.T) {
	t.Parallel()

	for _, value := range []string{`"5"`, `null`, `true`, `{}`, `-5`, `1.005`} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			var money entities.Money

			require.ErrorIs(t, json.Unmarshal([]byte(value), &money), entities.ErrInvalidParam)
		})
	}
}
