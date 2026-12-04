package entities_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

func TestNewUser(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		login        string
		passwordHash string
		wantErr      bool
	}{
		{name: "valid", login: "user", passwordHash: "hash"},
		{name: "empty login", login: "", passwordHash: "hash", wantErr: true},
		{name: "empty password hash", login: "user", passwordHash: "", wantErr: true},
		{name: "null character in login", login: "us\x00er", passwordHash: "hash", wantErr: true},
		{name: "login of 255 characters", login: strings.Repeat("я", 255), passwordHash: "hash"},
		{name: "login of 256 characters", login: strings.Repeat("я", 256), passwordHash: "hash", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			user, err := entities.NewUser(test.login, test.passwordHash)

			if test.wantErr {
				require.ErrorIs(t, err, entities.ErrInvalidParam)
				assert.Nil(t, user)

				return
			}

			require.NoError(t, err)
			assert.Zero(t, user.ID())
			assert.Equal(t, test.login, user.Login())
			assert.Equal(t, test.passwordHash, user.PasswordHash())
		})
	}
}

func TestUserSetID(t *testing.T) {
	t.Parallel()

	user, err := entities.NewUser("user", "hash")
	require.NoError(t, err)

	require.ErrorIs(t, user.SetID(0), entities.ErrInvalidParam)
	require.ErrorIs(t, user.SetID(-1), entities.ErrInvalidParam)
	assert.Zero(t, user.ID())

	require.NoError(t, user.SetID(42))
	assert.Equal(t, int64(42), user.ID())
}
