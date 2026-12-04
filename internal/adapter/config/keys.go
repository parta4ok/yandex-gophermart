package config

// Ключи настроек.
const (
	keyAddress         = "http.address"
	keyDatabaseURI     = "database.uri"
	keyAccrualAddress  = "accrual.address"
	keySigningKey      = "auth.signing_key"
	keyTokenTTL        = "auth.token_ttl"
	keyCookieSecure    = "auth.cookie_secure"
	keyLogLevel        = "log.level"
	keyRequestTimeout  = "accrual.request_timeout"
	keyWorkerCount     = "worker.count"
	keyBatchSize       = "worker.batch_size"
	keyPollInterval    = "worker.poll_interval"
	keyRetryDelay      = "worker.retry_delay"
	keyLeaseDuration   = "worker.lease_duration"
	keyShutdownTimeout = "application.shutdown_timeout"
)

// Значения по умолчанию.
const (
	defaultAddress = "localhost:8080"
	// defaultSigningKey — общеизвестный учебный ключ: он опубликован вместе с
	// кодом и не защищает токены от подделки.
	defaultSigningKey      = "insecure-training-key-do-not-use-in-production"
	defaultTokenTTL        = "24h"
	defaultCookieSecure    = "false"
	defaultLogLevel        = "info"
	defaultRequestTimeout  = "5s"
	defaultWorkerCount     = 4
	defaultBatchSize       = 32
	defaultPollInterval    = "1s"
	defaultRetryDelay      = "1s"
	defaultLeaseDuration   = "30s"
	defaultShutdownTimeout = "10s"
)

// minSigningKeyLength — наименьшая длина ключа подписи в байтах.
const minSigningKeyLength = 32

// option связывает настройку с флагом командной строки и переменной окружения.
type option struct {
	key     string
	flag    string
	env     string
	usage   string
	boolean bool
}

// options перечисляет настройки, доступные извне.
var options = []option{
	{key: keyAddress, flag: "a", env: "RUN_ADDRESS", usage: "server address (default " + defaultAddress + ")"},
	{key: keyDatabaseURI, flag: "d", env: "DATABASE_URI", usage: "database connection URI (required)"},
	{key: keyAccrualAddress, flag: "r", env: "ACCRUAL_SYSTEM_ADDRESS", usage: "accrual system address (required)"},
	{key: keySigningKey, flag: "s", env: "JWT_SECRET", usage: "token signing key (default is a public training key)"},
	{key: keyTokenTTL, flag: "token-ttl", env: "TOKEN_TTL", usage: "token lifetime (default " + defaultTokenTTL + ")"},
	{key: keyCookieSecure, flag: "cookie-secure", env: "COOKIE_SECURE", boolean: true,
		usage: "send the token cookie over HTTPS only (default " + defaultCookieSecure + ")"},
	{key: keyLogLevel, flag: "log-level", env: "LOG_LEVEL",
		usage: "debug, info, warn or error (default " + defaultLogLevel + ")"},
}
