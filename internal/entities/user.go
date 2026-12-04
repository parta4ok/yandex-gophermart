package entities

import "github.com/pkg/errors"

// User — зарегистрированный пользователь системы лояльности. Вместо пароля
// пользователь хранит только его хеш.
type User struct {
	id           int64
	login        string
	passwordHash string
}

// NewUser создаёт пользователя с логином и хешем пароля. Идентификатор нового
// пользователя не задан: его назначает хранилище через SetID. Возвращает ошибку
// ErrInvalidParam, если логин пуст, длиннее MaxLoginLength символов или
// содержит нулевой символ либо хеш пароля пуст.
func NewUser(userLogin, passwordHash string) (*User, error) {
	if err := login(userLogin).validate(); err != nil {
		return nil, errors.Wrap(err, "new user")
	}

	if passwordHash == "" {
		return nil, errors.Wrap(ErrInvalidParam, "new user: password hash is empty")
	}

	return &User{login: userLogin, passwordHash: passwordHash}, nil
}

// SetID назначает пользователю идентификатор. Возвращает ошибку
// ErrInvalidParam, если идентификатор не положителен.
func (u *User) SetID(id int64) error {
	if id <= 0 {
		return errors.Wrap(ErrInvalidParam, "set user id: id is not positive")
	}

	u.id = id

	return nil
}

// ID возвращает идентификатор пользователя или 0, если он ещё не назначен.
func (u *User) ID() int64 {
	return u.id
}

// Login возвращает логин пользователя.
func (u *User) Login() string {
	return u.login
}

// PasswordHash возвращает хеш пароля пользователя.
func (u *User) PasswordHash() string {
	return u.passwordHash
}
