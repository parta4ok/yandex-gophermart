// Package zaplog реализует порт журналирования библиотекой zap. Сообщения
// записываются в формате JSON.
package zaplog

import (
	"io"

	"github.com/pkg/errors"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/parta4ok/yandex-gophermart/toolkit/config"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger"
)

// Logger — реализация logger.Logger на основе zap.
type Logger struct {
	sugar *zap.SugaredLogger
}

// NewLogger создаёт логгер, записывающий в output сообщения не ниже уровня из
// настроек. Возвращает ошибку logger.ErrInvalidParam, если настройки или
// получатель не заданы либо уровень неизвестен.
func NewLogger(settings config.LoggerConfig, output io.Writer) (*Logger, error) {
	if settings == nil || output == nil {
		return nil, errors.Wrap(logger.ErrInvalidParam, "new zap logger: dependency is nil")
	}

	level, err := zapcore.ParseLevel(settings.LogLevel())
	if err != nil {
		return nil, errors.Wrapf(logger.ErrInvalidParam, "new zap logger: %v", err)
	}

	encoder := zap.NewProductionEncoderConfig()
	encoder.EncodeTime = zapcore.RFC3339TimeEncoder

	core := zapcore.NewCore(zapcore.NewJSONEncoder(encoder), zapcore.Lock(zapcore.AddSync(output)), level)

	return &Logger{sugar: zap.New(core).Sugar()}, nil
}

// Debug записывает отладочное сообщение.
func (l *Logger) Debug(message string, fields ...any) {
	l.sugar.Debugw(message, fields...)
}

// Info записывает сообщение о штатном событии.
func (l *Logger) Info(message string, fields ...any) {
	l.sugar.Infow(message, fields...)
}

// Warn записывает сообщение о проблеме, после которой работа продолжается.
func (l *Logger) Warn(message string, fields ...any) {
	l.sugar.Warnw(message, fields...)
}

// Error записывает сообщение о сбое, требующем внимания.
func (l *Logger) Error(message string, fields ...any) {
	l.sugar.Errorw(message, fields...)
}
