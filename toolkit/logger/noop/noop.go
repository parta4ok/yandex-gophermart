// Package noop реализует порт журналирования, отбрасывающий все сообщения.
// Применяется в тестах.
package noop

// Logger отбрасывает все сообщения.
type Logger struct{}

// NewLogger создаёт логгер, отбрасывающий все сообщения.
func NewLogger() *Logger {
	return &Logger{}
}

// Debug отбрасывает сообщение.
func (l *Logger) Debug(string, ...any) {}

// Info отбрасывает сообщение.
func (l *Logger) Info(string, ...any) {}

// Warn отбрасывает сообщение.
func (l *Logger) Warn(string, ...any) {}

// Error отбрасывает сообщение.
func (l *Logger) Error(string, ...any) {}
