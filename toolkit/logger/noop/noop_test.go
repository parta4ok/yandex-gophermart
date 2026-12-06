package noop_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/parta4ok/yandex-gophermart/toolkit/logger"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger/noop"
)

var _ logger.Logger = (*noop.Logger)(nil)

func TestLoggerAcceptsMessages(t *testing.T) {
	t.Parallel()

	log := noop.NewLogger()

	assert.NotPanics(t, func() {
		log.Debug("message", "key", "value")
		log.Info("message")
		log.Warn("message")
		log.Error("message")
	})
}
