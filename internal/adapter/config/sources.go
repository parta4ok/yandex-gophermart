package config

import (
	"flag"
	"io"
	"strings"

	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/v2"
	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

// delimiter разделяет части ключа настройки.
const delimiter = "."

// sources создаёт источники настроек.
type sources struct{}

// defaults возвращает источник значений по умолчанию.
func (s sources) defaults() koanf.Provider {
	return s.provider(map[string]any{
		keyAddress:         defaultAddress,
		keySigningKey:      defaultSigningKey,
		keyTokenTTL:        defaultTokenTTL,
		keyCookieSecure:    defaultCookieSecure,
		keyLogLevel:        defaultLogLevel,
		keyRequestTimeout:  defaultRequestTimeout,
		keyWorkerCount:     defaultWorkerCount,
		keyBatchSize:       defaultBatchSize,
		keyPollInterval:    defaultPollInterval,
		keyRetryDelay:      defaultRetryDelay,
		keyLeaseDuration:   defaultLeaseDuration,
		keyShutdownTimeout: defaultShutdownTimeout,
	})
}

// flags возвращает источник из явно заданных флагов командной строки.
func (s sources) flags(args []string) (koanf.Provider, error) {
	flagSet := flag.NewFlagSet("gophermart", flag.ContinueOnError)
	flagSet.SetOutput(io.Discard)

	keys := make(map[string]string, len(options))

	for _, item := range options {
		keys[item.flag] = item.key

		if item.boolean {
			flagSet.Bool(item.flag, false, item.usage)

			continue
		}

		flagSet.String(item.flag, "", item.usage)
	}

	if err := flagSet.Parse(args); err != nil {
		return nil, errors.Wrapf(entities.ErrInvalidParam, "parse flags: %v", err)
	}

	// Сами аргументы в ошибку не попадают: среди них может оказаться секрет.
	if flagSet.NArg() > 0 {
		return nil, errors.Wrapf(entities.ErrInvalidParam, "parse flags: %d unexpected arguments", flagSet.NArg())
	}

	values := map[string]any{}

	flagSet.Visit(func(set *flag.Flag) {
		values[keys[set.Name]] = set.Value.String()
	})

	return s.provider(values), nil
}

// environment возвращает источник из переменных окружения в виде "ИМЯ=значение".
func (s sources) environment(environ []string) koanf.Provider {
	keys := make(map[string]string, len(options))
	for _, item := range options {
		keys[item.env] = item.key
	}

	values := map[string]any{}

	for _, variable := range environ {
		name, value, found := strings.Cut(variable, "=")
		if key, known := keys[name]; known && found {
			values[key] = value
		}
	}

	return s.provider(values)
}

// provider превращает плоский набор значений в источник настроек.
func (s sources) provider(values map[string]any) koanf.Provider {
	return confmap.Provider(values, delimiter)
}
