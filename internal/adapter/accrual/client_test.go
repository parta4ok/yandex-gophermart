package accrual_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/internal/adapter/accrual"
	"github.com/parta4ok/yandex-gophermart/internal/cases"
	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/toolkit/config/mocks"
)

var _ cases.AccrualClient = (*accrual.Client)(nil)

const number = "12345678903"

func settings(t *testing.T, baseURL string, timeout time.Duration) *mocks.MockHTTPClientConfig {
	t.Helper()

	config := mocks.NewMockHTTPClientConfig(gomock.NewController(t))
	config.EXPECT().BaseURL().Return(baseURL).AnyTimes()
	config.EXPECT().RequestTimeout().Return(timeout).AnyTimes()

	return config
}

func request(t *testing.T, handler http.HandlerFunc, timeout time.Duration) (*entities.AccrualResult, error) {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client, err := accrual.NewClient(settings(t, server.URL, timeout))
	require.NoError(t, err)

	orderNumber, err := entities.NewOrderNumber(number)
	require.NoError(t, err)

	return client.OrderAccrual(t.Context(), orderNumber)
}

func respond(status int, body string) http.HandlerFunc {
	return func(resp http.ResponseWriter, _ *http.Request) {
		resp.WriteHeader(status)
		_, _ = io.WriteString(resp, body)
	}
}

func TestOrderAccrualSuccess(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		body    string
		status  entities.AccrualStatus
		kopecks int64
	}{
		{name: "registered", body: `{"order":"12345678903","status":"REGISTERED"}`,
			status: entities.AccrualStatusRegistered},
		{name: "processing", body: `{"order":"12345678903","status":"PROCESSING","accrual":0}`,
			status: entities.AccrualStatusProcessing},
		{name: "invalid", body: `{"order":"12345678903","status":"INVALID","accrual":null}`,
			status: entities.AccrualStatusInvalid},
		{name: "processed", body: `{"order":"12345678903","status":"PROCESSED","accrual":729.98}`,
			status: entities.AccrualStatusProcessed, kopecks: 72998},
		{name: "rounded", body: `{"order":"12345678903","status":"PROCESSED","accrual":10.005}`,
			status: entities.AccrualStatusProcessed, kopecks: 1001},
		{name: "without reward", body: `{"order":"12345678903","status":"PROCESSED"}`,
			status: entities.AccrualStatusProcessed},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			result, err := request(t, func(resp http.ResponseWriter, req *http.Request) {
				assert.Equal(t, http.MethodGet, req.Method)
				assert.Equal(t, "/api/orders/"+number, req.URL.Path)
				respond(http.StatusOK, test.body)(resp, req)
			}, time.Second)

			require.NoError(t, err)
			assert.Equal(t, number, result.Number().String())
			assert.Equal(t, test.status, result.Status())
			assert.Equal(t, test.kopecks, result.Accrual().Kopecks())
		})
	}
}

func TestOrderAccrualNotRegistered(t *testing.T) {
	t.Parallel()

	_, err := request(t, respond(http.StatusNoContent, ""), time.Second)

	require.ErrorIs(t, err, entities.ErrNotFound)
}

func TestOrderAccrualRateLimit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		header string
		pause  time.Duration
	}{
		{name: "seconds", header: "7", pause: 7 * time.Second},
		{name: "date", header: time.Now().Add(time.Hour).UTC().Format(http.TimeFormat), pause: time.Hour},
		{name: "past date", header: time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat), pause: time.Minute},
		{name: "missing", pause: time.Minute},
		{name: "zero", header: "0", pause: time.Minute},
		{name: "negative", header: "-5", pause: time.Minute},
		{name: "overflow", header: "99999999999999999", pause: time.Minute},
		{name: "garbage", header: "soon", pause: time.Minute},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := request(t, func(resp http.ResponseWriter, req *http.Request) {
				if test.header != "" {
					resp.Header().Set("Retry-After", test.header)
				}

				respond(http.StatusTooManyRequests, "No more than N requests per minute allowed")(resp, req)
			}, time.Second)

			var rateLimit *entities.RateLimitError
			require.ErrorAs(t, err, &rateLimit)
			assert.InDelta(t, test.pause, rateLimit.RetryAfter(), float64(5*time.Second))
		})
	}
}

func TestOrderAccrualFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{name: "server error", handler: respond(http.StatusInternalServerError, "")},
		{name: "unexpected status", handler: respond(http.StatusNotFound, "")},
		{name: "redirect", handler: func(resp http.ResponseWriter, req *http.Request) {
			http.Redirect(resp, req, "/elsewhere", http.StatusFound)
		}},
		{name: "broken body", handler: respond(http.StatusOK, "{")},
		{name: "another order", handler: respond(http.StatusOK, `{"order":"9278923470","status":"PROCESSED"}`)},
		{name: "unknown status", handler: respond(http.StatusOK, `{"order":"12345678903","status":"NEW"}`)},
		{name: "negative accrual",
			handler: respond(http.StatusOK, `{"order":"12345678903","status":"PROCESSED","accrual":-1}`)},
		{name: "textual accrual",
			handler: respond(http.StatusOK, `{"order":"12345678903","status":"PROCESSED","accrual":"5"}`)},
		{name: "timeout", handler: func(_ http.ResponseWriter, req *http.Request) {
			<-req.Context().Done()
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			result, err := request(t, test.handler, 200*time.Millisecond)

			require.Error(t, err)
			assert.NotErrorIs(t, err, entities.ErrNotFound)
			assert.Nil(t, result)

			var rateLimit *entities.RateLimitError
			assert.False(t, errors.As(err, &rateLimit))
		})
	}
}

func TestOrderAccrualRejectsEmptyNumber(t *testing.T) {
	t.Parallel()

	client, err := accrual.NewClient(settings(t, "http://127.0.0.1:1", time.Second))
	require.NoError(t, err)

	_, err = client.OrderAccrual(t.Context(), entities.OrderNumber{})
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	orderNumber, err := entities.NewOrderNumber(number)
	require.NoError(t, err)

	_, err = client.OrderAccrual(t.Context(), orderNumber)
	require.Error(t, err)
}

func TestNewClientRejectsInvalidSettings(t *testing.T) {
	t.Parallel()

	_, err := accrual.NewClient(nil)
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = accrual.NewClient(settings(t, "", time.Second))
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = accrual.NewClient(settings(t, "http://localhost", 0))
	require.ErrorIs(t, err, entities.ErrInvalidParam)
}

func TestOrderAccrualRejectsExtraData(t *testing.T) {
	t.Parallel()

	const valid = `{"order":"12345678903","status":"PROCESSED","accrual":5}`

	bodies := map[string]string{
		"trailing garbage": valid + "garbage",
		"second object":    valid + valid,
		"trailing brace":   valid + "}",
		"too large":        valid + strings.Repeat(" ", 1<<20),
	}

	for name, body := range bodies {
		result, err := request(t, respond(http.StatusOK, body), time.Second)

		require.Error(t, err, name)
		assert.Nil(t, result, name)
	}
}

func TestOrderAccrualAllowsTrailingSpace(t *testing.T) {
	t.Parallel()

	result, err := request(t,
		respond(http.StatusOK, `{"order":"12345678903","status":"PROCESSED","accrual":5}`+" \r\n\t"), time.Second)

	require.NoError(t, err)
	assert.Equal(t, int64(500), result.Accrual().Kopecks())
}
