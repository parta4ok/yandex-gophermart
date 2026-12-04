package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/toolkit/config"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger"
)

// errNotStarted означает обращение к хранилищу до успешного запуска.
var errNotStarted = errors.New("storage is not started")

// Storage хранит данные сервиса в PostgreSQL. Перед использованием хранилище
// нужно запустить методом Start.
type Storage struct {
	uri  string
	log  logger.Logger
	pool *pgxpool.Pool
}

// NewStorage создаёт хранилище. Возвращает ошибку entities.ErrInvalidParam,
// если настройки или логгер не заданы.
func NewStorage(settings config.DatabaseConfig, log logger.Logger) (*Storage, error) {
	if settings == nil || log == nil {
		return nil, errors.Wrap(entities.ErrInvalidParam, "new storage: dependency is nil")
	}

	return &Storage{uri: settings.DatabaseURI(), log: log}, nil
}

// Start приводит схему базы данных к актуальной версии и открывает пул
// соединений. Метод вызывается один раз до обращения к остальным методам.
func (s *Storage) Start(ctx context.Context) error {
	if s.pool != nil {
		return errors.New("start storage: already started")
	}

	if err := s.migrate(ctx); err != nil {
		return errors.Wrap(err, "start storage")
	}

	pool, err := pgxpool.New(ctx, s.uri)
	if err != nil {
		return errors.Wrap(err, "start storage: open pool")
	}

	if err = pool.Ping(ctx); err != nil {
		pool.Close()

		return errors.Wrap(err, "start storage: ping database")
	}

	s.pool = pool
	s.log.Info("storage started")

	return nil
}

// Stop закрывает пул соединений, дожидаясь возврата занятых соединений не
// дольше, чем позволяет ctx. Остановка незапущенного хранилища не является
// ошибкой.
func (s *Storage) Stop(ctx context.Context) error {
	if s.pool == nil {
		return nil
	}

	closed := make(chan struct{})

	go func() {
		defer close(closed)

		s.pool.Close()
	}()

	select {
	case <-closed:
		s.log.Info("storage stopped")

		return nil
	case <-ctx.Done():
		return errors.Wrap(ctx.Err(), "stop storage")
	}
}

// inTransaction выполняет action в транзакции: фиксирует её при успехе и
// откатывает при ошибке.
func (s *Storage) inTransaction(ctx context.Context, action func(pgx.Tx) error) error {
	if s.pool == nil {
		return errNotStarted
	}

	options := pgx.TxOptions{IsoLevel: pgx.ReadCommitted}
	if err := pgx.BeginTxFunc(ctx, s.pool, options, action); err != nil {
		return errors.Wrap(err, "transaction")
	}

	return nil
}
