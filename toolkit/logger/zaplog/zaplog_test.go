package zaplog_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/toolkit/config/mocks"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger/zaplog"
)

var _ logger.Logger = (*zaplog.Logger)(nil)

func settings(t *testing.T, level string) *mocks.MockLoggerConfig {
	t.Helper()

	config := mocks.NewMockLoggerConfig(gomock.NewController(t))
	config.EXPECT().LogLevel().Return(level).AnyTimes()

	return config
}

func TestLoggerWritesFields(t *testing.T) {
	t.Parallel()

	output := &bytes.Buffer{}

	log, err := zaplog.NewLogger(settings(t, "debug"), output)
	require.NoError(t, err)

	log.Debug("debug message", "key", "value")
	log.Info("info message", "count", 2)
	log.Warn("warn message")
	log.Error("error message")

	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	require.Len(t, lines, 4)

	for index, level := range []string{"debug", "info", "warn", "error"} {
		record := map[string]any{}
		require.NoError(t, json.Unmarshal([]byte(lines[index]), &record))
		assert.Equal(t, level, record["level"])
		assert.Equal(t, level+" message", record["msg"])
	}

	assert.Contains(t, lines[0], `"key":"value"`)
	assert.Contains(t, lines[1], `"count":2`)
}

func TestLoggerSkipsMessagesBelowLevel(t *testing.T) {
	t.Parallel()

	output := &bytes.Buffer{}

	log, err := zaplog.NewLogger(settings(t, "warn"), output)
	require.NoError(t, err)

	log.Debug("hidden")
	log.Info("hidden")
	log.Warn("visible")

	assert.NotContains(t, output.String(), "hidden")
	assert.Contains(t, output.String(), "visible")
}

func TestNewLoggerRejectsInvalidParameters(t *testing.T) {
	t.Parallel()

	_, err := zaplog.NewLogger(settings(t, "loud"), &bytes.Buffer{})
	require.ErrorIs(t, err, logger.ErrInvalidParam)

	_, err = zaplog.NewLogger(nil, &bytes.Buffer{})
	require.ErrorIs(t, err, logger.ErrInvalidParam)

	_, err = zaplog.NewLogger(settings(t, "info"), nil)
	require.ErrorIs(t, err, logger.ErrInvalidParam)
}
