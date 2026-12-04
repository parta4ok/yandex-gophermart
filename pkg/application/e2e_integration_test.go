//go:build integration

package application_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/parta4ok/yandex-gophermart/pkg/application"
)

const startTimeout = 30 * time.Second

// temporaryDatabase создаёт пустую базу на сервере из TEST_DATABASE_URI и
// удаляет её по окончании теста.
func temporaryDatabase(t *testing.T) string {
	t.Helper()

	serverURI := os.Getenv("TEST_DATABASE_URI")
	require.NotEmpty(t, serverURI, "set TEST_DATABASE_URI, see docker-compose.test.yml")

	parsed, err := url.Parse(serverURI)
	require.NoError(t, err)

	name := "gophermart_e2e_" + strings.ToLower(rand.Text())
	execute := func(query string) {
		ctx, cancel := context.WithTimeout(context.Background(), startTimeout)
		defer cancel()

		connection, connectErr := pgx.Connect(ctx, serverURI)
		require.NoError(t, connectErr)

		defer func() { require.NoError(t, connection.Close(ctx)) }()

		_, execErr := connection.Exec(ctx, query)
		require.NoError(t, execErr)
	}

	execute("CREATE DATABASE " + name)
	t.Cleanup(func() { execute("DROP DATABASE " + name + " WITH (FORCE)") })

	parsed.Path = "/" + name

	return parsed.String()
}

func unusedAddress(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	address := listener.Addr().String()
	require.NoError(t, listener.Close())

	return address
}

func waitFor(t *testing.T, address string) {
	t.Helper()

	require.Eventually(t, func() bool {
		connection, err := net.Dial("tcp", address)

		return err == nil && connection.Close() == nil
	}, startTimeout, 50*time.Millisecond, "nothing listens on %s", address)
}

// startAccrual запускает систему расчёта из cmd/accrual и возвращает её адрес.
func startAccrual(t *testing.T) string {
	t.Helper()

	name := "accrual_" + runtime.GOOS + "_" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name = "accrual_windows_amd64"
	}

	binary, err := filepath.Abs(filepath.Join("..", "..", "cmd", "accrual", name))
	require.NoError(t, err)

	if _, err = os.Stat(binary); err != nil {
		t.Skipf("no accrual binary for this platform: %s", name)
	}

	address := unusedAddress(t)
	command := exec.Command(binary, "-a", address, "-d", temporaryDatabase(t))
	command.Dir = t.TempDir()
	require.NoError(t, command.Start())
	t.Cleanup(func() {
		_ = command.Process.Kill()
		_ = command.Wait()
	})
	waitFor(t, address)

	return address
}

// startService запускает приложение и проверяет по окончании теста, что оно
// корректно остановилось.
func startService(t *testing.T, accrualAddress string) string {
	t.Helper()

	address := unusedAddress(t)
	service, err := application.New(
		[]string{"-a", address, "-d", temporaryDatabase(t), "-r", accrualAddress},
		nil, application.WithLogOutput(io.Discard))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)

	go func() { finished <- service.Run(ctx) }()

	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-finished)
	})
	waitFor(t, address)

	return address
}

type client struct {
	base  string
	token string
}

func (c client) call(t *testing.T, method, path, contentType, body string) (int, string, http.Header) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), method, c.base+path, bytes.NewBufferString(body))
	require.NoError(t, err)

	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}

	if c.token != "" {
		request.Header.Set("Authorization", c.token)
	}

	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)

	defer func() { require.NoError(t, response.Body.Close()) }()

	content, err := io.ReadAll(response.Body)
	require.NoError(t, err)

	return response.StatusCode, string(content), response.Header
}

func TestServiceFromRegistrationToWithdrawal(t *testing.T) {
	t.Parallel()

	const (
		jsonContent = "application/json"
		textContent = "text/plain"
		order       = "12345678903"
	)

	accrualAddress := startAccrual(t)
	system := client{base: "http://" + accrualAddress}

	status, _, _ := system.call(t, http.MethodPost, "/api/goods", jsonContent,
		`{"match":"Bork","reward":10,"reward_type":"%"}`)
	require.Equal(t, http.StatusOK, status)

	status, _, _ = system.call(t, http.MethodPost, "/api/orders", jsonContent,
		`{"order":"`+order+`","goods":[{"description":"Bork kettle","price":7000}]}`)
	require.Equal(t, http.StatusAccepted, status)

	user := client{base: "http://" + startService(t, accrualAddress)}

	status, _, header := user.call(t, http.MethodPost, "/api/user/register", jsonContent,
		`{"login":"user","password":"secret"}`)
	require.Equal(t, http.StatusOK, status)

	user.token = header.Get("Authorization")
	require.NotEmpty(t, user.token)

	status, _, _ = user.call(t, http.MethodPost, "/api/user/orders", textContent, order)
	require.Equal(t, http.StatusAccepted, status)

	require.Eventually(t, func() bool {
		_, body, _ := user.call(t, http.MethodGet, "/api/user/orders", "", "")

		return strings.Contains(body, `"status":"PROCESSED","accrual":700`)
	}, startTimeout, 200*time.Millisecond)

	_, body, _ := user.call(t, http.MethodGet, "/api/user/balance", "", "")
	assert.JSONEq(t, `{"current":700,"withdrawn":0}`, body)

	status, _, _ = user.call(t, http.MethodPost, "/api/user/balance/withdraw", jsonContent,
		`{"order":"2377225624","sum":200.5}`)
	require.Equal(t, http.StatusOK, status)

	status, _, _ = user.call(t, http.MethodPost, "/api/user/balance/withdraw", jsonContent,
		`{"order":"9278923470","sum":500}`)
	assert.Equal(t, http.StatusPaymentRequired, status)

	_, body, _ = user.call(t, http.MethodGet, "/api/user/balance", "", "")
	assert.JSONEq(t, `{"current":499.5,"withdrawn":200.5}`, body)

	status, body, _ = user.call(t, http.MethodGet, "/api/user/withdrawals", "", "")
	require.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, `"order":"2377225624","sum":200.5`)
}
