package cases_test

import (
	"context"
	"testing"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/internal/cases"
	"github.com/parta4ok/yandex-gophermart/internal/cases/mocks"
	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

var errBroken = errors.New("broken dependency")

const (
	decoyHash = "decoy hash"
	userHash  = "user hash"
	userToken = "token"
	userID    = int64(7)
)

type authFixture struct {
	storage *mocks.MockUserStorage
	hasher  *mocks.MockPasswordHasher
	tokens  *mocks.MockTokenService
	service *cases.AuthService
}

func newAuthFixture(t *testing.T) authFixture {
	t.Helper()

	controller := gomock.NewController(t)
	fixture := authFixture{
		storage: mocks.NewMockUserStorage(controller),
		hasher:  mocks.NewMockPasswordHasher(controller),
		tokens:  mocks.NewMockTokenService(controller),
	}

	fixture.hasher.EXPECT().Hash(gomock.Any(), gomock.Any()).Return(decoyHash, nil)

	service, err := cases.NewAuthService(t.Context(), fixture.storage, fixture.hasher, fixture.tokens)
	require.NoError(t, err)

	fixture.service = service

	return fixture
}

func newCredentials(t *testing.T) entities.Credentials {
	t.Helper()

	credentials, err := entities.NewCredentials("user", "secret")
	require.NoError(t, err)

	return credentials
}

func storedUser(t *testing.T) *entities.User {
	t.Helper()

	user, err := entities.NewUser("user", userHash)
	require.NoError(t, err)
	require.NoError(t, user.SetID(userID))

	return user
}

func TestNewAuthService(t *testing.T) {
	t.Parallel()

	controller := gomock.NewController(t)
	storage := mocks.NewMockUserStorage(controller)
	hasher := mocks.NewMockPasswordHasher(controller)
	tokens := mocks.NewMockTokenService(controller)

	_, err := cases.NewAuthService(t.Context(), nil, hasher, tokens)
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = cases.NewAuthService(t.Context(), storage, nil, tokens)
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = cases.NewAuthService(t.Context(), storage, hasher, nil)
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	hasher.EXPECT().Hash(gomock.Any(), gomock.Any()).Return("", errBroken)

	_, err = cases.NewAuthService(t.Context(), storage, hasher, tokens)
	require.ErrorIs(t, err, errBroken)
}

func TestAuthServiceRegister(t *testing.T) {
	t.Parallel()

	fixture := newAuthFixture(t)

	gomock.InOrder(
		fixture.hasher.EXPECT().Hash(gomock.Any(), "secret").Return(userHash, nil),
		fixture.storage.EXPECT().CreateUser(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, user *entities.User) error {
				assert.Equal(t, "user", user.Login())
				assert.Equal(t, userHash, user.PasswordHash())

				return user.SetID(userID)
			}),
		fixture.tokens.EXPECT().Issue(gomock.Any(), userID).Return(userToken, nil),
	)

	token, err := fixture.service.Register(t.Context(), newCredentials(t))

	require.NoError(t, err)
	assert.Equal(t, userToken, token)
}

func TestAuthServiceRegisterFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		hashErr   error
		createErr error
		issueErr  error
		want      error
	}{
		{name: "hasher fails", hashErr: errBroken, want: errBroken},
		{name: "login is taken", createErr: entities.ErrConflict, want: entities.ErrConflict},
		{name: "storage fails", createErr: errBroken, want: errBroken},
		{name: "token service fails", issueErr: errBroken, want: errBroken},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			fixture := newAuthFixture(t)
			fixture.hasher.EXPECT().Hash(gomock.Any(), "secret").Return(userHash, test.hashErr)

			if test.hashErr == nil {
				fixture.storage.EXPECT().CreateUser(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, user *entities.User) error {
						if test.createErr != nil {
							return test.createErr
						}

						return user.SetID(userID)
					})
			}

			if test.hashErr == nil && test.createErr == nil {
				fixture.tokens.EXPECT().Issue(gomock.Any(), userID).Return("", test.issueErr)
			}

			token, err := fixture.service.Register(t.Context(), newCredentials(t))

			require.ErrorIs(t, err, test.want)
			assert.Empty(t, token)
		})
	}
}

func TestAuthServiceRejectsEmptyCredentials(t *testing.T) {
	t.Parallel()

	fixture := newAuthFixture(t)

	_, err := fixture.service.Register(t.Context(), entities.Credentials{})
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = fixture.service.Login(t.Context(), entities.Credentials{})
	require.ErrorIs(t, err, entities.ErrInvalidParam)
}

func TestAuthServiceLogin(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		findErr    error
		compareErr error
		issueErr   error
		want       error
	}{
		{name: "success"},
		{name: "unknown login", findErr: entities.ErrNotFound, compareErr: entities.ErrUnauthorized,
			want: entities.ErrUnauthorized},
		{name: "unknown login matching the decoy password", findErr: entities.ErrNotFound,
			want: entities.ErrUnauthorized},
		{name: "unknown login and broken hasher", findErr: entities.ErrNotFound, compareErr: errBroken,
			want: errBroken},
		{name: "wrong password", compareErr: entities.ErrUnauthorized, want: entities.ErrUnauthorized},
		{name: "storage fails", findErr: errBroken, want: errBroken},
		{name: "hasher fails", compareErr: errBroken, want: errBroken},
		{name: "token service fails", issueErr: errBroken, want: errBroken},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			fixture := newAuthFixture(t)

			var user *entities.User
			if test.findErr == nil {
				user = storedUser(t)
			}

			fixture.storage.EXPECT().UserByLogin(gomock.Any(), "user").Return(user, test.findErr)

			switch {
			case errors.Is(test.findErr, entities.ErrNotFound):
				fixture.hasher.EXPECT().Compare(gomock.Any(), decoyHash, "secret").Return(test.compareErr)
			case test.findErr == nil:
				fixture.hasher.EXPECT().Compare(gomock.Any(), userHash, "secret").Return(test.compareErr)
			}

			if test.findErr == nil && test.compareErr == nil {
				fixture.tokens.EXPECT().Issue(gomock.Any(), userID).Return(userToken, test.issueErr)
			}

			token, err := fixture.service.Login(t.Context(), newCredentials(t))

			if test.want != nil {
				require.ErrorIs(t, err, test.want)
				assert.NotErrorIs(t, err, entities.ErrNotFound)
				assert.Empty(t, token)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, userToken, token)
		})
	}
}
