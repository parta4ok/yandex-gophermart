package entities_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

func TestNewCredentials(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		login    string
		password string
		wantErr  bool
	}{
		{name: "valid", login: "user", password: "secret"},
		{name: "empty login", login: "", password: "secret", wantErr: true},
		{name: "empty password", login: "user", password: "", wantErr: true},
		{name: "null character in login", login: "us\x00er", password: "secret", wantErr: true},
		{name: "login of 255 characters", login: strings.Repeat("я", 255), password: "secret"},
		{name: "login of 256 characters", login: strings.Repeat("я", 256), password: "secret", wantErr: true},
		{name: "password of 72 bytes", login: "user", password: strings.Repeat("a", 72)},
		{name: "password of 73 bytes", login: "user", password: strings.Repeat("a", 73), wantErr: true},
		{name: "password of 37 two-byte characters", login: "user", password: strings.Repeat("я", 37), wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			credentials, err := entities.NewCredentials(test.login, test.password)

			if test.wantErr {
				require.ErrorIs(t, err, entities.ErrInvalidParam)
				assert.Equal(t, entities.Credentials{}, credentials)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, test.login, credentials.Login())
			assert.Equal(t, test.password, credentials.Password())
		})
	}
}

func TestZeroCredentialsAreInvalid(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, entities.Credentials{}.Validate(), entities.ErrInvalidParam)
}
