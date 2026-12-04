// Package config описывает настройки компонентов сервиса небольшими
// интерфейсами по областям. Каждый компонент принимает только нужный ему
// интерфейс и не зависит от того, откуда получены значения.
package config

import "time"

//go:generate go tool mockgen -source=config.go -destination=mocks/config.go -package=mocks

// HTTPServerConfig настраивает HTTP-сервер.
type HTTPServerConfig interface {
	// Address возвращает адрес и порт, на которых сервер принимает запросы.
	Address() string
}

// DatabaseConfig настраивает подключение к базе данных.
type DatabaseConfig interface {
	// DatabaseURI возвращает адрес подключения к базе данных.
	DatabaseURI() string
}

// HTTPClientConfig настраивает клиент внешней HTTP-системы.
type HTTPClientConfig interface {
	// BaseURL возвращает адрес внешней системы со схемой и без косой черты в
	// конце.
	BaseURL() string
	// RequestTimeout возвращает наибольшую длительность одного запроса.
	RequestTimeout() time.Duration
}

// WorkerPoolConfig настраивает пул фоновых обработчиков.
type WorkerPoolConfig interface {
	// WorkerCount возвращает число одновременно работающих обработчиков.
	WorkerCount() int
	// BatchSize возвращает наибольшее число заданий, получаемых за один раз.
	BatchSize() int
	// PollInterval возвращает паузу между получениями заданий.
	PollInterval() time.Duration
	// RetryDelay возвращает паузу между окончанием обработки незавершённого
	// задания и его повторной выдачей.
	RetryDelay() time.Duration
	// LeaseDuration возвращает, на сколько полученное задание закрепляется за
	// обработчиком; дольше этого обработка не длится.
	LeaseDuration() time.Duration
}

// TokenConfig настраивает токены аутентификации.
type TokenConfig interface {
	// SigningKey возвращает ключ подписи токенов. Значение секретно и не должно
	// попадать в лог.
	SigningKey() []byte
	// TokenTTL возвращает срок жизни токена.
	TokenTTL() time.Duration
}

// CookieConfig настраивает cookie аутентификации.
type CookieConfig interface {
	// CookieSecure сообщает, передаётся ли cookie только по HTTPS.
	CookieSecure() bool
}

// LoggerConfig настраивает журналирование.
type LoggerConfig interface {
	// LogLevel возвращает наименьший уровень записываемых сообщений: debug,
	// info, warn или error.
	LogLevel() string
}

// GracefulStopConfig настраивает корректную остановку.
type GracefulStopConfig interface {
	// ShutdownTimeout возвращает время, отведённое на остановку.
	ShutdownTimeout() time.Duration
}
