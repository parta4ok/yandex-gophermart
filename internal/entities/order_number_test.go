package entities_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

func TestNewOrderNumber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{name: "eleven digits", value: "12345678903"},
		{name: "ten digits", value: "9278923470"},
		{name: "nine digits", value: "346436439"},
		{name: "withdrawal example", value: "2377225624"},
		{name: "leading zeros", value: "0012345678903"},
		{name: "longer than 64-bit integer", value: strings.Repeat("2377225624", 3)},
		{name: "255 digits", value: strings.Repeat("0", 244) + "12345678903"},
		{name: "256 digits", value: strings.Repeat("0", 245) + "12345678903", wantErr: true},
		{name: "wrong checksum", value: "12345678904", wantErr: true},
		{name: "wrong long checksum", value: strings.Repeat("2377225624", 3) + "1", wantErr: true},
		{name: "empty", value: "", wantErr: true},
		{name: "letters", value: "1234567890a", wantErr: true},
		{name: "inner space", value: "123456 78903", wantErr: true},
		{name: "sign", value: "-12345678903", wantErr: true},
		{name: "non-ascii digits", value: "١٨", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			number, err := entities.NewOrderNumber(test.value)

			if test.wantErr {
				require.ErrorIs(t, err, entities.ErrInvalidOrderNumber)
				assert.True(t, number.IsZero())

				return
			}

			require.NoError(t, err)
			assert.False(t, number.IsZero())
			assert.Equal(t, test.value, number.String())
		})
	}
}
