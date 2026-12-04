// Package middleware содержит независимые от сервиса обработчики HTTP,
// оборачивающие другие обработчики: журналирование, восстановление после паники,
// сжатие, ограничение размера тела и передачу пользователя в контексте.
package middleware

import "github.com/pkg/errors"

// ErrInvalidParam означает недопустимый параметр при создании обработчика.
var ErrInvalidParam = errors.New("invalid middleware parameter")
