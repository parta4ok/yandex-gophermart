// Package accrual реализует клиент внешней системы расчёта начислений баллов
// лояльности.
//
// Клиент выполняет по одному запросу на вызов: повторы и паузы после
// ограничения частоты — задача вызывающей стороны.
package accrual

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/toolkit/config"
)

const (
	// ordersPath — путь запроса сведений о заказе.
	ordersPath = "/api/orders/"
	// retryAfterHeader — заголовок с паузой после превышения частоты запросов.
	retryAfterHeader = "Retry-After"
	// defaultRetryAfter — пауза, если система расчёта не сообщила корректную.
	defaultRetryAfter = time.Minute
	// maxResponseSize ограничивает размер читаемого ответа.
	maxResponseSize = 1 << 20
)

// orderResponse — тело успешного ответа системы расчёта.
type orderResponse struct {
	Order   string          `json:"order"`
	Status  string          `json:"status"`
	Accrual json.RawMessage `json:"accrual"`
}

// Client получает сведения о расчёте начислений по HTTP.
type Client struct {
	baseURL string
	client  *http.Client
}

// NewClient создаёт клиент системы расчёта. Возвращает ошибку
// entities.ErrInvalidParam, если настройки не заданы, адрес пуст или время
// запроса не положительно.
func NewClient(settings config.HTTPClientConfig) (*Client, error) {
	if settings == nil || settings.BaseURL() == "" || settings.RequestTimeout() <= 0 {
		return nil, errors.Wrap(entities.ErrInvalidParam, "new accrual client: invalid settings")
	}

	client := &http.Client{
		Timeout: settings.RequestTimeout(),
		// Протокол системы расчёта не предусматривает перенаправлений.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	return &Client{baseURL: settings.BaseURL(), client: client}, nil
}

// OrderAccrual запрашивает расчёт по номеру заказа. Возвращает ошибку
// entities.ErrNotFound, если заказ не зарегистрирован в системе расчёта,
// *entities.RateLimitError при превышении частоты запросов и другую ошибку при
// сбое или некорректном ответе.
func (c *Client) OrderAccrual(
	ctx context.Context,
	number entities.OrderNumber,
) (result *entities.AccrualResult, err error) {
	if number.IsZero() {
		return nil, errors.Wrap(entities.ErrInvalidParam, "order accrual: order number is empty")
	}

	address := c.baseURL + ordersPath + number.String()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return nil, errors.Wrap(err, "order accrual: new request")
	}

	response, err := c.client.Do(request)
	if err != nil {
		return nil, errors.Wrap(err, "order accrual: send request")
	}

	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil && err == nil {
			result, err = nil, errors.Wrap(closeErr, "order accrual: close response")
		}
	}()

	switch response.StatusCode {
	case http.StatusOK:
		return c.decode(response.Body, number)
	case http.StatusNoContent:
		return nil, errors.Wrap(entities.ErrNotFound, "order accrual: order is not registered")
	case http.StatusTooManyRequests:
		pause := c.retryAfter(response.Header.Get(retryAfterHeader))

		return nil, errors.Wrap(entities.NewRateLimitError(pause), "order accrual")
	default:
		return nil, errors.Errorf("order accrual: unexpected status %d", response.StatusCode)
	}
}

// decode разбирает тело успешного ответа и проверяет, что оно относится к
// запрошенному заказу.
func (c *Client) decode(body io.Reader, number entities.OrderNumber) (*entities.AccrualResult, error) {
	// Лишний байт сверх ограничения отличает слишком большой ответ от ответа
	// предельного размера.
	data, err := io.ReadAll(io.LimitReader(body, maxResponseSize+1))
	if err != nil {
		return nil, errors.Wrap(err, "order accrual: read response")
	}

	if len(data) > maxResponseSize {
		return nil, errors.New("order accrual: response is too large")
	}

	// json.Unmarshal, в отличие от Decoder, отклоняет данные после объекта.
	var payload orderResponse
	if err = json.Unmarshal(data, &payload); err != nil {
		return nil, errors.Wrap(err, "order accrual: decode response")
	}

	if payload.Order != number.String() {
		return nil, errors.New("order accrual: response is about another order")
	}

	var accrual entities.Money

	if raw := string(payload.Accrual); raw != "" && raw != "null" {
		money, err := entities.NewRoundedMoney(raw)
		if err != nil {
			return nil, errors.Wrap(err, "order accrual: read accrual")
		}

		accrual = money
	}

	result, err := entities.NewAccrualResult(number, entities.AccrualStatus(payload.Status), accrual)
	if err != nil {
		return nil, errors.Wrap(err, "order accrual: read response")
	}

	return result, nil
}

// retryAfter разбирает паузу, заданную числом секунд или датой HTTP.
func (c *Client) retryAfter(value string) time.Duration {
	seconds, err := strconv.ParseInt(value, 10, 64)
	if err == nil && seconds > 0 && seconds <= math.MaxInt64/int64(time.Second) {
		return time.Duration(seconds) * time.Second
	}

	if moment, parseErr := http.ParseTime(value); parseErr == nil {
		if pause := time.Until(moment); pause > 0 {
			return pause
		}
	}

	return defaultRetryAfter
}
