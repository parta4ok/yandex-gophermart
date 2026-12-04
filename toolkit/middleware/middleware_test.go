package middleware_test

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/toolkit/logger/mocks"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger/noop"
	"github.com/parta4ok/yandex-gophermart/toolkit/middleware"
)

func compress(t *testing.T, value string) *bytes.Buffer {
	t.Helper()

	buffer := &bytes.Buffer{}
	writer := gzip.NewWriter(buffer)
	_, err := writer.Write([]byte(value))
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	return buffer
}

func serve(handler http.Handler, req *http.Request) *httptest.ResponseRecorder {
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)

	return resp
}

func echo(resp http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		resp.WriteHeader(http.StatusBadRequest)

		return
	}

	resp.WriteHeader(http.StatusAccepted)
	_, _ = resp.Write(body)
}

func TestConstructorsRejectInvalidParameters(t *testing.T) {
	t.Parallel()

	_, err := middleware.NewLogging(nil)
	require.ErrorIs(t, err, middleware.ErrInvalidParam)

	_, err = middleware.NewRecovery(nil)
	require.ErrorIs(t, err, middleware.ErrInvalidParam)

	_, err = middleware.NewCompression(nil)
	require.ErrorIs(t, err, middleware.ErrInvalidParam)

	_, err = middleware.NewBodyLimit(0)
	require.ErrorIs(t, err, middleware.ErrInvalidParam)
}

func TestLoggingWritesRequestWithoutSecrets(t *testing.T) {
	t.Parallel()

	log := mocks.NewMockLogger(gomock.NewController(t))

	var fields []any

	log.EXPECT().Info("request handled", gomock.Any()).Do(func(_ string, values ...any) { fields = values })

	logging, err := middleware.NewLogging(log)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/user/login", strings.NewReader(`{"password":"hidden"}`))
	req.Header.Set("Authorization", "Bearer hidden-token")

	serve(logging.Handler(http.HandlerFunc(echo)), req)

	record := map[string]any{}
	for index := 0; index < len(fields); index += 2 {
		name, ok := fields[index].(string)
		require.True(t, ok)

		record[name] = fields[index+1]
	}

	assert.Equal(t, "/api/user/login", record["uri"])
	assert.Equal(t, http.MethodPost, record["method"])
	assert.Equal(t, http.StatusAccepted, record["status"])
	assert.Equal(t, len(`{"password":"hidden"}`), record["size"])
	assert.Contains(t, record, "duration")
	assert.Len(t, record, 5)
}

func TestLoggingReportsImplicitStatus(t *testing.T) {
	t.Parallel()

	log := mocks.NewMockLogger(gomock.NewController(t))
	log.EXPECT().Info("request handled", "uri", "/", "method", http.MethodGet,
		"duration", gomock.Any(), "status", http.StatusOK, "size", 0)

	logging, err := middleware.NewLogging(log)
	require.NoError(t, err)

	serve(logging.Handler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})),
		httptest.NewRequest(http.MethodGet, "/", http.NoBody))
}

func TestRecoveryAnswersInternalError(t *testing.T) {
	t.Parallel()

	log := mocks.NewMockLogger(gomock.NewController(t))
	log.EXPECT().Error("handler panicked", gomock.Any())

	recovery, err := middleware.NewRecovery(log)
	require.NoError(t, err)

	resp := serve(recovery.Handler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("secret detail")
	})), httptest.NewRequest(http.MethodGet, "/", http.NoBody))

	assert.Equal(t, http.StatusInternalServerError, resp.Code)
	assert.NotContains(t, resp.Body.String(), "secret detail")

	assert.PanicsWithValue(t, http.ErrAbortHandler, func() {
		serve(recovery.Handler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			panic(http.ErrAbortHandler)
		})), httptest.NewRequest(http.MethodGet, "/", http.NoBody))
	})
}

func newChain(t *testing.T, limit int64, handler http.HandlerFunc) http.Handler {
	t.Helper()

	compression, err := middleware.NewCompression(noop.NewLogger())
	require.NoError(t, err)

	bodyLimit, err := middleware.NewBodyLimit(limit)
	require.NoError(t, err)

	return compression.Handler(bodyLimit.Handler(handler))
}

func TestCompressionBothDirections(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodPost, "/", compress(t, "payload"))
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("Accept-Encoding", "br, gzip;q=0.5")

	resp := serve(newChain(t, 1024, echo), req)

	assert.Equal(t, http.StatusAccepted, resp.Code)
	assert.Equal(t, "gzip", resp.Header().Get("Content-Encoding"))
	assert.NotEmpty(t, resp.Header().Get("Content-Type"))

	reader, err := gzip.NewReader(resp.Body)
	require.NoError(t, err)

	body, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, "payload", string(body))
}

func TestCompressionIsOptional(t *testing.T) {
	t.Parallel()

	for _, accept := range []string{"", "br", "gzip;q=0", "gzip;q=bad"} {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("payload"))
		req.Header.Set("Accept-Encoding", accept)

		resp := serve(newChain(t, 1024, echo), req)

		assert.Empty(t, resp.Header().Get("Content-Encoding"), accept)
		assert.Equal(t, "payload", resp.Body.String(), accept)
	}
}

func TestCompressionSkipsEmptyResponse(t *testing.T) {
	t.Parallel()

	for _, status := range []int{0, http.StatusNoContent} {
		req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		req.Header.Set("Accept-Encoding", "gzip")

		resp := serve(newChain(t, 1024, func(resp http.ResponseWriter, _ *http.Request) {
			if status != 0 {
				resp.WriteHeader(status)
			}

			_, _ = resp.Write(nil)
		}), req)

		assert.Equal(t, max(status, http.StatusOK), resp.Code)
		assert.Empty(t, resp.Header().Get("Content-Encoding"))
		assert.Zero(t, resp.Body.Len())
	}
}

func TestCompressionRejectsBrokenBody(t *testing.T) {
	t.Parallel()

	full := compress(t, strings.Repeat("payload", 100)).Bytes()

	for name, body := range map[string][]byte{"header": []byte("not gzip"), "truncated": full[:len(full)-6]} {
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
		req.Header.Set("Content-Encoding", "gzip")

		assert.Equal(t, http.StatusBadRequest, serve(newChain(t, 4096, echo), req).Code, name)
	}
}

func TestBodyLimitAppliesAfterDecompression(t *testing.T) {
	t.Parallel()

	var readErr error

	handler := newChain(t, 100, func(_ http.ResponseWriter, req *http.Request) {
		_, readErr = io.ReadAll(req.Body)
	})

	req := httptest.NewRequest(http.MethodPost, "/", compress(t, strings.Repeat("a", 101)))
	req.Header.Set("Content-Encoding", "gzip")
	serve(handler, req)

	var tooLarge *http.MaxBytesError
	require.True(t, errors.As(readErr, &tooLarge))

	serve(handler, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(strings.Repeat("a", 100))))
	require.NoError(t, readErr)
}

func TestUserContext(t *testing.T) {
	t.Parallel()

	users := middleware.NewUsers()

	_, found := users.ID(t.Context())
	assert.False(t, found)

	userID, found := users.ID(middleware.NewUserContext(t.Context(), 7))
	assert.True(t, found)
	assert.Equal(t, int64(7), userID)
}
