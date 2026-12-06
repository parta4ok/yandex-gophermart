package application_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/pkg/application"
)

const trainingKeyWarning = "public training key"

func arguments(extra ...string) []string {
	return append([]string{"-d", "postgres://127.0.0.1:1/db?connect_timeout=1", "-r", "localhost:1"}, extra...)
}

func TestNewWarnsAboutTrainingKey(t *testing.T) {
	t.Parallel()

	output := &bytes.Buffer{}

	_, err := application.New(arguments(), nil, application.WithLogOutput(output))

	require.NoError(t, err)
	assert.Contains(t, output.String(), `"level":"warn"`)
	assert.Contains(t, output.String(), trainingKeyWarning)
	assert.NotContains(t, output.String(), "insecure-training-key")
}

func TestNewWithOwnKey(t *testing.T) {
	t.Parallel()

	output := &bytes.Buffer{}
	key := strings.Repeat("k", 32)

	_, err := application.New(arguments("-s", key), nil, application.WithLogOutput(output))

	require.NoError(t, err)
	assert.NotContains(t, output.String(), trainingKeyWarning)
	assert.NotContains(t, output.String(), key)
}

func TestNewRejectsInvalidSettings(t *testing.T) {
	t.Parallel()

	_, err := application.New(nil, nil)

	require.ErrorIs(t, err, entities.ErrInvalidParam)
}

func TestRunFailsWithoutDatabase(t *testing.T) {
	t.Parallel()

	created, err := application.New(arguments(), nil, application.WithLogOutput(&bytes.Buffer{}))
	require.NoError(t, err)

	require.Error(t, created.Run(t.Context()))
}
