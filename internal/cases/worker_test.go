package cases_test

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/internal/cases"
	"github.com/parta4ok/yandex-gophermart/internal/cases/mocks"
	"github.com/parta4ok/yandex-gophermart/internal/entities"
	configmocks "github.com/parta4ok/yandex-gophermart/toolkit/config/mocks"
	logmocks "github.com/parta4ok/yandex-gophermart/toolkit/logger/mocks"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger/noop"
)

const lease = 30 * time.Second

func poolSettings(t *testing.T, count, batch int) *configmocks.MockWorkerPoolConfig {
	t.Helper()

	config := configmocks.NewMockWorkerPoolConfig(gomock.NewController(t))
	config.EXPECT().WorkerCount().Return(count).AnyTimes()
	config.EXPECT().BatchSize().Return(batch).AnyTimes()
	config.EXPECT().PollInterval().Return(time.Second).AnyTimes()
	config.EXPECT().RetryDelay().Return(time.Second).AnyTimes()
	config.EXPECT().LeaseDuration().Return(lease).AnyTimes()

	return config
}

func pendingOrders(t *testing.T, count int) []*entities.Order {
	t.Helper()

	orders := make([]*entities.Order, count)
	for index := range orders {
		orders[index] = pendingOrder(t, entities.OrderStatusNew)
	}

	return orders
}

// run запускает обработчик внутри synctest и возвращает функцию остановки.
func run(t *testing.T, worker *cases.Worker) func() {
	t.Helper()

	finished := make(chan error, 1)
	go func() { finished <- worker.Start(t.Context()) }()

	return func() {
		require.NoError(t, worker.Stop(t.Context()))
		require.NoError(t, <-finished)
	}
}

func TestPauseGate(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		gate := cases.NewPauseGate()
		started := time.Now()

		require.NoError(t, gate.Wait(t.Context()))
		assert.Zero(t, time.Since(started))

		gate.Pause(time.Minute)
		gate.Pause(time.Second)

		go func() {
			time.Sleep(30 * time.Second)
			gate.Pause(time.Minute)
		}()

		require.NoError(t, gate.Wait(t.Context()))
		assert.Equal(t, 90*time.Second, time.Since(started), "the pause is extended while waiting")
	})
}

func TestPauseGateIsInterrupted(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		gate := cases.NewPauseGate()
		gate.Pause(time.Hour)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		started := time.Now()

		require.ErrorIs(t, gate.Wait(ctx), context.DeadlineExceeded)
		assert.Equal(t, time.Second, time.Since(started))
	})
}

// queue ведёт себя как хранилище заказов: выдаёт только заказы, срок которых
// наступил, закрепляет их на время аренды и учитывает отсрочки.
type queue struct {
	mutex  sync.Mutex
	orders []*entities.Order
	due    map[*entities.Order]time.Time
	limits []int
}

func newQueue(orders []*entities.Order) *queue {
	return &queue{orders: orders, due: map[*entities.Order]time.Time{}}
}

func (q *queue) claim(_ context.Context, limit int, duration time.Duration) ([]*entities.Order, error) {
	q.mutex.Lock()
	defer q.mutex.Unlock()

	q.limits = append(q.limits, limit)

	var claimed []*entities.Order

	for _, order := range q.orders {
		if len(claimed) < limit && !time.Now().Before(q.due[order]) {
			q.due[order] = time.Now().Add(duration)
			claimed = append(claimed, order)
		}
	}

	return claimed, nil
}

func (q *queue) postpone(_ context.Context, order *entities.Order, delay time.Duration) error {
	q.mutex.Lock()
	defer q.mutex.Unlock()

	q.due[order] = time.Now().Add(delay)

	return nil
}

// serve подключает очередь к моку обработчика.
func (q *queue) serve(processor *mocks.MockAccrualProcessor) {
	processor.EXPECT().Claim(gomock.Any(), gomock.Any(), lease).DoAndReturn(q.claim).AnyTimes()
	processor.EXPECT().Postpone(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(q.postpone).AnyTimes()
}

// polls записывает моменты опросов и наибольшее число одновременных.
type polls struct {
	mutex   sync.Mutex
	started time.Time
	at      []time.Duration
	active  map[*entities.Order]int
	running int
	peak    int
	overlap bool
}

func newPolls() *polls {
	return &polls{started: time.Now(), active: map[*entities.Order]int{}}
}

// run изображает опрос длительностью duration и возвращает его порядковый номер.
func (p *polls) run(order *entities.Order, duration time.Duration) int {
	p.mutex.Lock()
	p.at = append(p.at, time.Since(p.started))
	index := len(p.at)
	p.active[order]++
	p.running++
	p.peak = max(p.peak, p.running)
	p.overlap = p.overlap || p.active[order] > 1
	p.mutex.Unlock()

	time.Sleep(duration)

	p.mutex.Lock()
	defer p.mutex.Unlock()

	p.active[order]--
	p.running--

	return index
}

func TestWorkerDoesNotPollSlowOrderTwice(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		processor := mocks.NewMockAccrualProcessor(gomock.NewController(t))
		orders := newQueue(pendingOrders(t, 1))
		orders.serve(processor)

		history := newPolls()
		processor.EXPECT().Process(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, order *entities.Order) error {
				history.run(order, 5*time.Second)

				return nil
			}).AnyTimes()

		worker, err := cases.NewWorker(processor, poolSettings(t, 2, 32), noop.NewLogger())
		require.NoError(t, err)

		stop := run(t, worker)

		time.Sleep(14 * time.Second)
		stop()

		assert.False(t, history.overlap, "one order is never polled twice at the same time")
		assert.Equal(t, []time.Duration{0, 6 * time.Second, 12 * time.Second}, history.at,
			"the retry delay starts after the previous poll ends")
	})
}

func TestWorkerClaimsOnlyForFreeConsumers(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ count, batch, want int }{{count: 3, batch: 10, want: 3}, {count: 5, batch: 2, want: 2}} {
		synctest.Test(t, func(t *testing.T) {
			processor := mocks.NewMockAccrualProcessor(gomock.NewController(t))
			orders := newQueue(pendingOrders(t, 10))
			orders.serve(processor)

			history := newPolls()
			processor.EXPECT().Process(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, order *entities.Order) error {
					history.run(order, 10*time.Second)

					return nil
				}).AnyTimes()

			worker, err := cases.NewWorker(processor, poolSettings(t, test.count, test.batch), noop.NewLogger())
			require.NoError(t, err)

			stop := run(t, worker)

			time.Sleep(5 * time.Second)
			synctest.Wait()

			orders.mutex.Lock()
			assert.Equal(t, test.want, orders.limits[0])
			assert.Len(t, orders.due, test.count, "nothing waits in a queue behind busy consumers")
			orders.mutex.Unlock()

			stop()

			assert.Equal(t, test.count, history.peak)
		})
	}
}

func TestWorkerLimitsProcessingByLease(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		processor := mocks.NewMockAccrualProcessor(gomock.NewController(t))
		orders := newQueue(pendingOrders(t, 1))
		orders.serve(processor)

		started := time.Now()

		var interrupted time.Duration

		gomock.InOrder(
			processor.EXPECT().Process(gomock.Any(), gomock.Any()).DoAndReturn(
				func(ctx context.Context, _ *entities.Order) error {
					<-ctx.Done()
					interrupted = time.Since(started)

					return ctx.Err()
				}),
			processor.EXPECT().Process(gomock.Any(), gomock.Any()).Return(nil).AnyTimes(),
		)

		worker, err := cases.NewWorker(processor, poolSettings(t, 2, 2), noop.NewLogger())
		require.NoError(t, err)

		stop := run(t, worker)

		time.Sleep(time.Minute)
		stop()

		assert.Equal(t, lease, interrupted)
	})
}

func TestWorkerPausesAfterRateLimit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		controller := gomock.NewController(t)
		processor := mocks.NewMockAccrualProcessor(controller)
		log := logmocks.NewMockLogger(controller)
		log.EXPECT().Warn("accrual requests paused", "pause", time.Minute)

		orders := newQueue(pendingOrders(t, 1))
		orders.serve(processor)

		history := newPolls()
		processor.EXPECT().Process(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, order *entities.Order) error {
				if history.run(order, 0) == 1 {
					return errors.Wrap(entities.NewRateLimitError(time.Minute), "process")
				}

				return nil
			}).AnyTimes()

		worker, err := cases.NewWorker(processor, poolSettings(t, 2, 2), log)
		require.NoError(t, err)

		stop := run(t, worker)

		time.Sleep(61500 * time.Millisecond)
		stop()

		assert.Equal(t, []time.Duration{0, time.Minute, 61 * time.Second}, history.at)
	})
}

func TestWorkerReleasesOrderClaimedBeforePause(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		processor := mocks.NewMockAccrualProcessor(gomock.NewController(t))
		orders := pendingOrders(t, 2)
		started := time.Now()

		var released time.Duration

		gomock.InOrder(
			processor.EXPECT().Claim(gomock.Any(), 2, lease).Return(orders[:1], nil),
			// Пока выполняется второй захват, первый опрос получает 429.
			processor.EXPECT().Claim(gomock.Any(), 1, lease).DoAndReturn(
				func(context.Context, int, time.Duration) ([]*entities.Order, error) {
					time.Sleep(time.Second)

					return orders[1:], nil
				}),
			processor.EXPECT().Claim(gomock.Any(), gomock.Any(), lease).Return(nil, nil).AnyTimes(),
		)
		processor.EXPECT().Process(gomock.Any(), orders[0]).DoAndReturn(
			func(context.Context, *entities.Order) error {
				time.Sleep(1500 * time.Millisecond)

				return entities.NewRateLimitError(time.Minute)
			})
		processor.EXPECT().Postpone(gomock.Any(), orders[0], time.Minute).Return(nil)
		processor.EXPECT().Postpone(gomock.Any(), orders[1], gomock.Any()).DoAndReturn(
			func(_ context.Context, _ *entities.Order, delay time.Duration) error {
				released = time.Since(started) + delay

				return nil
			})

		worker, err := cases.NewWorker(processor, poolSettings(t, 2, 2), noop.NewLogger())
		require.NoError(t, err)

		stop := run(t, worker)

		time.Sleep(10 * time.Second)
		stop()

		assert.Equal(t, 61500*time.Millisecond, released, "the order is postponed to the end of the pause")
	})
}

func TestWorkerContinuesAfterErrors(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		controller := gomock.NewController(t)
		processor := mocks.NewMockAccrualProcessor(controller)
		log := logmocks.NewMockLogger(controller)
		orders := pendingOrders(t, 2)

		gomock.InOrder(
			processor.EXPECT().Claim(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, errBroken),
			processor.EXPECT().Claim(gomock.Any(), gomock.Any(), gomock.Any()).Return(orders[:1], nil),
			processor.EXPECT().Claim(gomock.Any(), gomock.Any(), gomock.Any()).Return(orders[1:], nil),
			processor.EXPECT().Claim(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes(),
		)
		processor.EXPECT().Process(gomock.Any(), orders[0]).Return(entities.ErrNotFound)
		processor.EXPECT().Process(gomock.Any(), orders[1]).Return(errBroken)
		processor.EXPECT().Postpone(gomock.Any(), orders[0], time.Second).Return(errBroken)
		processor.EXPECT().Postpone(gomock.Any(), orders[1], time.Second).Return(nil)
		log.EXPECT().Error("claim orders", "error", errBroken.Error())
		log.EXPECT().Debug("order is not registered in accrual", "order", orderNumber)
		log.EXPECT().Warn("postpone order", "order", orderNumber, "error", errBroken.Error())
		log.EXPECT().Warn("process order", "order", orderNumber, "error", errBroken.Error())

		worker, err := cases.NewWorker(processor, poolSettings(t, 1, 1), log)
		require.NoError(t, err)

		stop := run(t, worker)

		time.Sleep(5 * time.Second)
		stop()
	})
}

func TestWorkerStopsDuringPauseAndProcessing(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		processor := mocks.NewMockAccrualProcessor(gomock.NewController(t))
		orders := newQueue(pendingOrders(t, 2))
		orders.serve(processor)

		history := newPolls()
		processor.EXPECT().Process(gomock.Any(), gomock.Any()).DoAndReturn(
			func(ctx context.Context, order *entities.Order) error {
				if history.run(order, 0) == 1 {
					return entities.NewRateLimitError(time.Hour)
				}

				<-ctx.Done()

				return ctx.Err()
			}).MaxTimes(2)

		worker, err := cases.NewWorker(processor, poolSettings(t, 2, 2), noop.NewLogger())
		require.NoError(t, err)

		started := time.Now()
		stop := run(t, worker)

		synctest.Wait()
		stop()

		assert.Zero(t, time.Since(started), "stop does not wait for the pause end")
	})
}

func TestWorkerLifecycle(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		processor := mocks.NewMockAccrualProcessor(gomock.NewController(t))
		processor.EXPECT().Claim(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()

		stoppedEarly, err := cases.NewWorker(processor, poolSettings(t, 1, 1), noop.NewLogger())
		require.NoError(t, err)
		require.NoError(t, stoppedEarly.Stop(t.Context()))
		require.NoError(t, stoppedEarly.Start(t.Context()))

		worker, err := cases.NewWorker(processor, poolSettings(t, 1, 1), noop.NewLogger())
		require.NoError(t, err)

		stop := run(t, worker)

		synctest.Wait()
		require.Error(t, worker.Start(t.Context()))
		stop()
	})
}

func TestNewWorkerRejectsInvalidParameters(t *testing.T) {
	t.Parallel()

	processor := mocks.NewMockAccrualProcessor(gomock.NewController(t))

	_, err := cases.NewWorker(nil, poolSettings(t, 1, 1), noop.NewLogger())
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = cases.NewWorker(processor, nil, noop.NewLogger())
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = cases.NewWorker(processor, poolSettings(t, 1, 1), nil)
	require.ErrorIs(t, err, entities.ErrInvalidParam)

	_, err = cases.NewWorker(processor, poolSettings(t, 0, 1), noop.NewLogger())
	require.ErrorIs(t, err, entities.ErrInvalidParam)
}
