package entities

import "github.com/pkg/errors"

// MaxPasswordLength — наибольшая длина пароля в байтах. Алгоритм bcrypt не
// принимает более длинные пароли.
const MaxPasswordLength = 72

// Credentials — пара логин и пароль, с которой пользователь регистрируется или
// входит в систему. Пароль хранится в открытом виде только до хеширования:
// значение не следует сохранять и записывать в лог.
type Credentials struct {
	login    string
	password string
}

// NewCredentials создаёт пару логин и пароль. Возвращает ошибку
// ErrInvalidParam, если пара не проходит проверку Validate.
func NewCredentials(userLogin, password string) (Credentials, error) {
	credentials := Credentials{login: userLogin, password: password}
	if err := credentials.Validate(); err != nil {
		return Credentials{}, errors.Wrap(err, "new credentials")
	}

	return credentials, nil
}

// Validate проверяет, что логин и пароль не пусты, логин не длиннее
// MaxLoginLength символов и не содержит нулевого символа, а пароль не длиннее
// MaxPasswordLength байт. При нарушении возвращает ошибку ErrInvalidParam.
func (c Credentials) Validate() error {
	if err := login(c.login).validate(); err != nil {
		return errors.Wrap(err, "validate credentials")
	}

	if c.password == "" {
		return errors.Wrap(ErrInvalidParam, "password is empty")
	}

	if len(c.password) > MaxPasswordLength {
		return errors.Wrap(ErrInvalidParam, "password is too long")
	}

	return nil
}

// Login возвращает логин.
func (c Credentials) Login() string {
	return c.login
}

// Password возвращает пароль в открытом виде.
func (c Credentials) Password() string {
	return c.password
}
