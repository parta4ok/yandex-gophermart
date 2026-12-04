// Package bcrypt хеширует пароли алгоритмом bcrypt, который сам добавляет к
// каждому паролю индивидуальную соль.
package bcrypt

import (
	"context"

	"github.com/pkg/errors"
	"golang.org/x/crypto/bcrypt"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

// Hasher хеширует и проверяет пароли со стандартной стоимостью bcrypt.
type Hasher struct {
	cost int
}

// NewHasher создаёт Hasher.
func NewHasher() *Hasher {
	return &Hasher{cost: bcrypt.DefaultCost}
}

// Hash возвращает хеш пароля. Возвращает ошибку entities.ErrInvalidParam, если
// пароль длиннее, чем принимает bcrypt.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", errors.Wrap(err, "hash password")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), h.cost)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return "", errors.Wrap(entities.ErrInvalidParam, "hash password: password is too long")
	}

	if err != nil {
		return "", errors.Wrap(err, "hash password")
	}

	return string(hash), nil
}

// Compare проверяет, что хеш получен из пароля. Возвращает ошибку
// entities.ErrUnauthorized, если пароль не подходит, и другую ошибку, если хеш
// повреждён.
func (h *Hasher) Compare(ctx context.Context, hash, password string) error {
	if err := ctx.Err(); err != nil {
		return errors.Wrap(err, "compare password")
	}

	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return errors.Wrap(entities.ErrUnauthorized, "compare password: mismatch")
	}

	if err != nil {
		return errors.Wrap(err, "compare password")
	}

	return nil
}
