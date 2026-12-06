// Package logger описывает порт журналирования, не зависящий от конкретной
// библиотеки. Реализации находятся во вложенных пакетах.
package logger

import "github.com/pkg/errors"

//go:generate go tool mockgen -source=logger.go -destination=mocks/logger.go -package=mocks

// ErrInvalidParam означает недопустимый параметр при создании компонента
// журналирования.
var ErrInvalidParam = errors.New("invalid logger parameter")

// Logger записывает сообщения с полями. Поля передаются парами "имя, значение".
// Секреты, пароли и токены передавать в поля нельзя.
type Logger interface {
	// Debug записывает отладочное сообщение.
	Debug(message string, fields ...any)
	// Info записывает сообщение о штатном событии.
	Info(message string, fields ...any)
	// Warn записывает сообщение о проблеме, после которой работа продолжается.
	Warn(message string, fields ...any)
	// Error записывает сообщение о сбое, требующем внимания.
	Error(message string, fields ...any)
}
