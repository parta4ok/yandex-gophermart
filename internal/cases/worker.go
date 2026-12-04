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

// job — захваченный заказ и момент, до которого его нужно обработать.
type job struct {
	order    *entities.Order
	deadline time.Time
}

// Worker в фоне обрабатывает незавершённые заказы пулом из фиксированного числа
// обработчиков. Диспетчер захватывает заказы на срок аренды по числу свободных
// обработчиков. После обработки следующий опрос заказа откладывается на паузу
// перед повтором. Обработка не длится дольше аренды, поэтому один заказ не
// обрабатывается дважды одновременно.
type Worker struct {
	processor AccrualProcessor
	log       logger.Logger
	gate      *PauseGate

	count        int
	batchSize    int
	pollInterval time.Duration
	retryDelay   time.Duration
	lease        time.Duration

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
		lease:        settings.LeaseDuration(),
		done:         make(chan struct{}),
	}

	if worker.count <= 0 || worker.batchSize <= 0 || worker.pollInterval <= 0 ||
		worker.retryDelay <= 0 || worker.lease <= 0 {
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

	// Каждый обработчик представлен одним жетоном в free, пока свободен. Заказов
	// захватывается не больше, чем есть жетонов, поэтому захваченный заказ не
	// ждёт в очереди и его аренда не истекает впустую.
	jobs := make(chan job, w.count)
	free := make(chan struct{}, w.count)

	var pool sync.WaitGroup

	for range w.count {
		free <- struct{}{}

		pool.Go(func() { w.consume(ctx, jobs, free) })
	}

	w.dispatch(ctx, jobs, free)
	close(jobs)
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

// dispatch захватывает заказы для свободных обработчиков, пока не отменён ctx.
// Если нашлось меньше заказов, чем можно было взять, следующий захват
// выполняется через интервал опроса.
func (w *Worker) dispatch(ctx context.Context, jobs chan<- job, free chan struct{}) {
	for w.gate.Wait(ctx) == nil {
		limit := w.reserve(ctx, free)
		if limit == 0 {
			return
		}

		claimed := w.claim(ctx, limit, jobs)
		for range limit - claimed {
			free <- struct{}{}
		}

		if claimed == limit {
			continue
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(w.pollInterval):
		}
	}
}

// reserve дожидается свободного обработчика и забирает жетоны всех свободных, но
// не больше размера партии. Возвращает 0, если ctx отменён или за время
// ожидания началась пауза: тогда жетон возвращается.
func (w *Worker) reserve(ctx context.Context, free chan struct{}) int {
	select {
	case <-ctx.Done():
		return 0
	case <-free:
	}

	if w.gate.remaining() > 0 {
		free <- struct{}{}

		if w.gate.Wait(ctx) != nil {
			return 0
		}

		<-free
	}

	reserved := 1

	for reserved < w.batchSize {
		select {
		case <-free:
			reserved++
		default:
			return reserved
		}
	}

	return reserved
}

// claim захватывает не больше limit заказов, передаёт их обработчикам и
// возвращает их число.
func (w *Worker) claim(ctx context.Context, limit int, jobs chan<- job) int {
	// Срок отсчитывается до захвата, поэтому наступает не позже конца аренды.
	deadline := time.Now().Add(w.lease)

	orders, err := w.processor.Claim(ctx, limit, w.lease)
	if err != nil {
		if ctx.Err() == nil {
			w.log.Error("claim orders", "error", err.Error())
		}

		return 0
	}

	orders = orders[:min(len(orders), limit)]
	for _, order := range orders {
		jobs <- job{order: order, deadline: deadline}
	}

	return len(orders)
}

// consume обрабатывает захваченные заказы и после каждого объявляет обработчика
// свободным. При остановке оставшиеся заказы не обрабатываются и вернутся в
// опрос по истечении аренды.
func (w *Worker) consume(ctx context.Context, jobs <-chan job, free chan<- struct{}) {
	for claimed := range jobs {
		if ctx.Err() == nil {
			w.work(ctx, claimed)
		}

		free <- struct{}{}
	}
}

// work обрабатывает один заказ и назначает время его следующего опроса. Во время
// общей паузы заказ не удерживается, а откладывается до её конца.
func (w *Worker) work(ctx context.Context, claimed job) {
	if pause := w.gate.remaining(); pause > 0 {
		w.postpone(ctx, claimed.order, pause)

		return
	}

	processing, cancel := context.WithDeadline(ctx, claimed.deadline)
	defer cancel()

	delay := w.retryDelay
	if err := w.processor.Process(processing, claimed.order); err != nil {
		if ctx.Err() != nil {
			return
		}

		delay = w.handle(claimed.order, err)
	}

	w.postpone(ctx, claimed.order, delay)
}

// postpone назначает следующий опрос заказа. При неудаче заказ вернётся в опрос
// по истечении аренды.
func (w *Worker) postpone(ctx context.Context, order *entities.Order, delay time.Duration) {
	if err := w.processor.Postpone(ctx, order, delay); err != nil && ctx.Err() == nil {
		w.log.Warn("postpone order", "order", order.Number().String(), "error", err.Error())
	}
}

// handle реагирует на неудачную обработку заказа и возвращает, через какое время
// опросить его снова.
func (w *Worker) handle(order *entities.Order, err error) time.Duration {
	var rateLimit *entities.RateLimitError

	switch {
	case errors.As(err, &rateLimit):
		w.gate.Pause(rateLimit.RetryAfter())
		w.log.Warn("accrual requests paused", "pause", rateLimit.RetryAfter())

		return max(rateLimit.RetryAfter(), w.retryDelay)
	case errors.Is(err, entities.ErrNotFound):
		w.log.Debug("order is not registered in accrual", "order", order.Number().String())
	default:
		w.log.Warn("process order", "order", order.Number().String(), "error", err.Error())
	}

	return w.retryDelay
}
