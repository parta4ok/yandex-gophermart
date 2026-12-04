package bcrypt_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/internal/adapter/security/bcrypt"
	"github.com/parta4ok/yandex-gophermart/internal/cases"
	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

var _ cases.PasswordHasher = (*bcrypt.Hasher)(nil)

func TestHasher(t *testing.T) {
	t.Parallel()

	hasher := bcrypt.NewHasher()

	first, err := hasher.Hash(t.Context(), "secret")
	require.NoError(t, err)

	second, err := hasher.Hash(t.Context(), "secret")
	require.NoError(t, err)

	assert.NotEqual(t, first, second, "every hash has its own salt")
	assert.NotContains(t, first, "secret")
	require.NoError(t, hasher.Compare(t.Context(), first, "secret"))
	require.NoError(t, hasher.Compare(t.Context(), second, "secret"))
	require.ErrorIs(t, hasher.Compare(t.Context(), first, "Secret"), entities.ErrUnauthorized)
}

func TestHasherFailures(t *testing.T) {
	t.Parallel()

	hasher := bcrypt.NewHasher()

	_, err := hasher.Hash(t.Context(), strings.Repeat("a", 73))
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	err = hasher.Compare(t.Context(), "broken hash", "secret")
	require.Error(t, err)
	assert.NotErrorIs(t, err, entities.ErrUnauthorized)

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = hasher.Hash(canceled, "secret")
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorIs(t, hasher.Compare(canceled, "hash", "secret"), context.Canceled)
}
