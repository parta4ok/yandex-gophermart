package config

import (
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/knadh/koanf/v2"
	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

// Config — проверенные настройки сервиса. Реализует интерфейсы пакета
// toolkit/config.
type Config struct {
	address         string
	databaseURI     string
	accrualURL      string
	signingKey      string
	tokenTTL        time.Duration
	cookieSecure    bool
	logLevel        string
	requestTimeout  time.Duration
	workerCount     int
	batchSize       int
	pollInterval    time.Duration
	retryDelay      time.Duration
	leaseDuration   time.Duration
	shutdownTimeout time.Duration
}

// NewConfig загружает настройки из значений по умолчанию, аргументов командной
// строки args (без имени программы) и переменных окружения environ вида
// "ИМЯ=значение". Возвращает ошибку entities.ErrInvalidParam, называющую
// настройку, если обязательное значение отсутствует или заданное неверно.
func NewConfig(args, environ []string) (*Config, error) {
	factory := sources{}

	flags, err := factory.flags(args)
	if err != nil {
		return nil, errors.Wrap(err, "new config")
	}

	loader := koanf.New(delimiter)

	// Источники перечислены по возрастанию приоритета. Новый источник, например
	// файл, добавляется элементом этого списка.
	for _, source := range []koanf.Provider{factory.defaults(), flags, factory.environment(environ)} {
		if err = loader.Load(source, nil); err != nil {
			return nil, errors.Wrap(err, "new config: load source")
		}
	}

	config := &Config{}
	if err = config.read(loader); err != nil {
		return nil, errors.Wrap(err, "new config")
	}

	return config, nil
}

// Address возвращает адрес и порт HTTP-сервера.
func (c *Config) Address() string {
	return c.address
}

// DatabaseURI возвращает адрес подключения к базе данных.
func (c *Config) DatabaseURI() string {
	return c.databaseURI
}

// BaseURL возвращает адрес системы расчёта начислений.
func (c *Config) BaseURL() string {
	return c.accrualURL
}

// RequestTimeout возвращает наибольшую длительность запроса к системе расчёта.
func (c *Config) RequestTimeout() time.Duration {
	return c.requestTimeout
}

// WorkerCount возвращает число фоновых обработчиков.
func (c *Config) WorkerCount() int {
	return c.workerCount
}

// BatchSize возвращает число заказов, получаемых на обработку за один раз.
func (c *Config) BatchSize() int {
	return c.batchSize
}

// PollInterval возвращает паузу между получениями заказов на обработку.
func (c *Config) PollInterval() time.Duration {
	return c.pollInterval
}

// RetryDelay возвращает, через какое время незавершённый заказ опрашивается
// повторно.
func (c *Config) RetryDelay() time.Duration {
	return c.retryDelay
}

// LeaseDuration возвращает, на сколько захваченный заказ закрепляется за
// обработчиком.
func (c *Config) LeaseDuration() time.Duration {
	return c.leaseDuration
}

// SigningKey возвращает копию ключа подписи токенов.
func (c *Config) SigningKey() []byte {
	return []byte(c.signingKey)
}

// SigningKeyIsPublic сообщает, что используется общеизвестный учебный ключ
// подписи, о чём следует предупредить при запуске.
func (c *Config) SigningKeyIsPublic() bool {
	return c.signingKey == defaultSigningKey
}

// TokenTTL возвращает срок жизни токена.
func (c *Config) TokenTTL() time.Duration {
	return c.tokenTTL
}

// CookieSecure сообщает, передаётся ли cookie с токеном только по HTTPS.
func (c *Config) CookieSecure() bool {
	return c.cookieSecure
}

// LogLevel возвращает уровень журналирования.
func (c *Config) LogLevel() string {
	return c.logLevel
}

// ShutdownTimeout возвращает время, отведённое на остановку сервиса.
func (c *Config) ShutdownTimeout() time.Duration {
	return c.shutdownTimeout
}

// read заполняет настройки из загруженных значений и проверяет их.
func (c *Config) read(loader *koanf.Koanf) error {
	c.databaseURI = loader.String(keyDatabaseURI)
	if c.databaseURI == "" {
		return c.invalid(keyDatabaseURI, "is required")
	}

	c.workerCount = loader.Int(keyWorkerCount)
	c.batchSize = loader.Int(keyBatchSize)

	steps := []func(*koanf.Koanf) error{
		c.readAddress,
		c.readAccrualURL,
		c.readAuth,
		c.readLogLevel,
		c.readDurations,
	}

	for _, step := range steps {
		if err := step(loader); err != nil {
			return err
		}
	}

	return nil
}

// readAddress проверяет, что адрес сервера состоит из узла и числового порта.
func (c *Config) readAddress(loader *koanf.Koanf) error {
	c.address = loader.String(keyAddress)

	_, port, err := net.SplitHostPort(c.address)
	if err != nil {
		return c.invalid(keyAddress, "must be host:port")
	}

	if _, err = strconv.ParseUint(port, 10, 16); err != nil {
		return c.invalid(keyAddress, "has an invalid port")
	}

	return nil
}

// readAccrualURL читает адрес системы расчёта, дополняя его схемой http.
func (c *Config) readAccrualURL(loader *koanf.Koanf) error {
	address := loader.String(keyAccrualAddress)
	if address == "" {
		return c.invalid(keyAccrualAddress, "is required")
	}

	if !strings.Contains(address, "://") {
		address = "http://" + address
	}

	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return c.invalid(keyAccrualAddress, "must be an HTTP address")
	}

	c.accrualURL = strings.TrimRight(address, "/")

	return nil
}

// readAuth читает настройки аутентификации.
func (c *Config) readAuth(loader *koanf.Koanf) error {
	c.signingKey = loader.String(keySigningKey)
	if len(c.signingKey) < minSigningKeyLength {
		return c.invalid(keySigningKey, "is shorter than "+strconv.Itoa(minSigningKeyLength)+" bytes")
	}

	secure, err := strconv.ParseBool(loader.String(keyCookieSecure))
	if err != nil {
		return c.invalid(keyCookieSecure, "must be true or false")
	}

	c.cookieSecure = secure

	return nil
}

// readLogLevel читает уровень журналирования.
func (c *Config) readLogLevel(loader *koanf.Koanf) error {
	c.logLevel = loader.String(keyLogLevel)

	switch c.logLevel {
	case "debug", "info", "warn", "error":
		return nil
	default:
		return c.invalid(keyLogLevel, "must be debug, info, warn or error")
	}
}

// readDurations читает длительности; каждая должна быть не меньше секунды.
func (c *Config) readDurations(loader *koanf.Koanf) error {
	targets := map[string]*time.Duration{
		keyTokenTTL:        &c.tokenTTL,
		keyRequestTimeout:  &c.requestTimeout,
		keyPollInterval:    &c.pollInterval,
		keyRetryDelay:      &c.retryDelay,
		keyLeaseDuration:   &c.leaseDuration,
		keyShutdownTimeout: &c.shutdownTimeout,
	}

	for key, target := range targets {
		duration, err := time.ParseDuration(loader.String(key))
		if err != nil || duration < time.Second {
			return c.invalid(key, "must be a duration of at least one second")
		}

		*target = duration
	}

	return nil
}

// invalid возвращает ошибку о неверной настройке, называя её флаг и переменную
// окружения. Значение настройки в ошибку не попадает.
func (c *Config) invalid(key, reason string) error {
	name := key

	for _, item := range options {
		if item.key == key {
			name = "-" + item.flag + " / " + item.env
		}
	}

	return errors.Wrapf(entities.ErrInvalidParam, "setting %s %s", name, reason)
}
