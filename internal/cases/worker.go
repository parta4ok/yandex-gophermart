package cases

import (
	"context"
	"sync"
	"time"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
	"github.com/parta4ok/yandex-gophermart/toolkit/config"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger"
)

// PauseGate приостанавливает всех обработчиков сразу, например после того, как
// внешняя система ограничила частоту запросов. Нулевое значение открыто и готово
// к использованию.
type PauseGate struct {
	mutex sync.Mutex
	until time.Time
}

// NewPauseGate создаёт открытый PauseGate.
func NewPauseGate() *PauseGate {
	return &PauseGate{}
}

// Pause закрывает проход на duration от текущего момента. Уже действующую более
// долгую паузу не сокращает.
func (g *PauseGate) Pause(duration time.Duration) {
	g.mutex.Lock()
	defer g.mutex.Unlock()

	if until := time.Now().Add(duration); until.After(g.until) {
		g.until = until
	}
}

// Wait блокируется, пока действует пауза, в том числе продлённая во время
// ожидания. Возвращает ошибку контекста, если он отменён.
func (g *PauseGate) Wait(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return errors.Wrap(err, "wait for pause end")
		}

		remaining := g.remaining()
		if remaining <= 0 {
			return nil
		}

		select {
		case <-ctx.Done():
		case <-time.After(remaining):
		}
	}
}

// remaining возвращает, сколько осталось до конца паузы.
func (g *PauseGate) remaining() time.Duration {
	g.mutex.Lock()
	defer g.mutex.Unlock()

	return time.Until(g.until)
}

// Worker в фоне обрабатывает незавершённые заказы. Диспетчер периодически
// получает партию заказов и раздаёт её пулу из фиксированного числа
// обработчиков. Заказ, который не удалось обработать, будет получен снова.
type Worker struct {
	processor AccrualProcessor
	log       logger.Logger
	gate      *PauseGate

	count        int
	batchSize    int
	pollInterval time.Duration
	retryDelay   time.Duration

	mutex   sync.Mutex
	started bool
	stopped bool
	cancel  context.CancelFunc
	done    chan struct{}
}

// NewWorker создаёт фоновый обработчик заказов. Возвращает ошибку
// entities.ErrInvalidParam, если зависимость не задана или какая-либо настройка
// не положительна.
func NewWorker(processor AccrualProcessor, settings config.WorkerPoolConfig, log logger.Logger) (*Worker, error) {
	if processor == nil || settings == nil || log == nil {
		return nil, errors.Wrap(entities.ErrInvalidParam, "new worker: dependency is nil")
	}

	worker := &Worker{
		processor:    processor,
		log:          log,
		gate:         NewPauseGate(),
		count:        settings.WorkerCount(),
		batchSize:    settings.BatchSize(),
		pollInterval: settings.PollInterval(),
		retryDelay:   settings.RetryDelay(),
		done:         make(chan struct{}),
	}

	if worker.count <= 0 || worker.batchSize <= 0 || worker.pollInterval <= 0 || worker.retryDelay <= 0 {
		return nil, errors.Wrap(entities.ErrInvalidParam, "new worker: settings must be positive")
	}

	return worker, nil
}

// Start обрабатывает заказы и блокируется до вызова Stop или отмены ctx.
// Запустить обработчик можно один раз; запуск после остановки ничего не делает.
func (w *Worker) Start(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	skip, err := w.markStarted(cancel)
	if err != nil || skip {
		return err
	}

	defer close(w.done)

	orders := make(chan *entities.Order)

	var pool sync.WaitGroup

	for range w.count {
		pool.Go(func() { w.consume(ctx, orders) })
	}

	w.dispatch(ctx, orders)
	close(orders)
	pool.Wait()

	return nil
}

// Stop прерывает обработку и паузы и дожидается завершения обработчиков не
// дольше, чем позволяет ctx.
func (w *Worker) Stop(ctx context.Context) error {
	w.mutex.Lock()
	w.stopped = true
	started, cancel := w.started, w.cancel
	w.mutex.Unlock()

	if !started {
		return nil
	}

	cancel()

	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return errors.Wrap(ctx.Err(), "stop worker")
	}
}

// markStarted отмечает запуск. Первое значение равно true, если обработчик уже
// остановлен и запускать его не нужно.
func (w *Worker) markStarted(cancel context.CancelFunc) (bool, error) {
	w.mutex.Lock()
	defer w.mutex.Unlock()

	if w.stopped {
		return true, nil
	}

	if w.started {
		return false, errors.New("start worker: already started")
	}

	w.started = true
	w.cancel = cancel

	return false, nil
}

// dispatch получает партии заказов и передаёт их обработчикам, пока не отменён
// ctx. Новая партия не запрашивается, пока не роздана предыдущая.
func (w *Worker) dispatch(ctx context.Context, orders chan<- *entities.Order) {
	for w.gate.Wait(ctx) == nil {
		claimed, err := w.processor.Claim(ctx, w.batchSize, w.retryDelay)
		if err != nil && ctx.Err() == nil {
			w.log.Error("claim orders", "error", err.Error())
		}

		for _, order := range claimed {
			select {
			case orders <- order:
			case <-ctx.Done():
				return
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(w.pollInterval):
		}
	}
}

// consume обрабатывает заказы из канала, соблюдая общую паузу.
func (w *Worker) consume(ctx context.Context, orders <-chan *entities.Order) {
	for order := range orders {
		if w.gate.Wait(ctx) != nil {
			return
		}

		if err := w.processor.Process(ctx, order); err != nil && ctx.Err() == nil {
			w.handle(order, err)
		}
	}
}

// handle реагирует на неудачную обработку заказа.
func (w *Worker) handle(order *entities.Order, err error) {
	var rateLimit *entities.RateLimitError

	switch {
	case errors.As(err, &rateLimit):
		w.gate.Pause(rateLimit.RetryAfter())
		w.log.Warn("accrual requests paused", "pause", rateLimit.RetryAfter())
	case errors.Is(err, entities.ErrNotFound):
		w.log.Debug("order is not registered in accrual", "order", order.Number().String())
	default:
		w.log.Warn("process order", "order", order.Number().String(), "error", err.Error())
	}
}
