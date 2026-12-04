package entities

import (
	"strings"
	"unicode/utf8"

	"github.com/pkg/errors"
)

// MaxLoginLength — наибольшая длина логина в символах.
const MaxLoginLength = 255

// login — логин пользователя: общие правила для Credentials и User.
type login string

// validate проверяет, что логин не пуст, не длиннее MaxLoginLength символов и
// не содержит нулевого символа, который нельзя сохранить в хранилище. При
// нарушении возвращает ошибку ErrInvalidParam.
func (l login) validate() error {
	if l == "" {
		return errors.Wrap(ErrInvalidParam, "login is empty")
	}

	if utf8.RuneCountInString(string(l)) > MaxLoginLength {
		return errors.Wrap(ErrInvalidParam, "login is too long")
	}

	if strings.ContainsRune(string(l), 0) {
		return errors.Wrap(ErrInvalidParam, "login contains a null character")
	}

	return nil
}
