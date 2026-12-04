package cases_test

import (
	"context"
	"sync"
	"sync/atomic"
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

func poolSettings(t *testing.T, count, batch int) *configmocks.MockWorkerPoolConfig {
	t.Helper()

	config := configmocks.NewMockWorkerPoolConfig(gomock.NewController(t))
	config.EXPECT().WorkerCount().Return(count).AnyTimes()
	config.EXPECT().BatchSize().Return(batch).AnyTimes()
	config.EXPECT().PollInterval().Return(time.Second).AnyTimes()
	config.EXPECT().RetryDelay().Return(time.Second).AnyTimes()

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

func TestWorkerLimitsConcurrency(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		processor := mocks.NewMockAccrualProcessor(gomock.NewController(t))
		orders := pendingOrders(t, 10)

		var active, peak, processed atomic.Int32

		gomock.InOrder(
			processor.EXPECT().Claim(gomock.Any(), 10, time.Second).Return(orders, nil),
			processor.EXPECT().Claim(gomock.Any(), 10, time.Second).Return(nil, nil).AnyTimes(),
		)
		processor.EXPECT().Process(gomock.Any(), gomock.Any()).DoAndReturn(
			func(context.Context, *entities.Order) error {
				current := active.Add(1)
				for seen := peak.Load(); current > seen && !peak.CompareAndSwap(seen, current); seen = peak.Load() {
				}

				time.Sleep(time.Second)
				active.Add(-1)
				processed.Add(1)

				return nil
			}).Times(len(orders))

		worker, err := cases.NewWorker(processor, poolSettings(t, 3, 10), noop.NewLogger())
		require.NoError(t, err)

		stop := run(t, worker)

		time.Sleep(time.Minute)
		stop()

		assert.Equal(t, int32(3), peak.Load())
		assert.Equal(t, int32(10), processed.Load())
	})
}

func TestWorkerPausesAfterRateLimit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		controller := gomock.NewController(t)
		processor := mocks.NewMockAccrualProcessor(controller)
		log := logmocks.NewMockLogger(controller)
		log.EXPECT().Warn("accrual requests paused", "pause", time.Minute)

		var (
			mutex  sync.Mutex
			calls  []time.Duration
			claims atomic.Int32
		)

		started := time.Now()
		orders := pendingOrders(t, 3)

		processor.EXPECT().Claim(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(context.Context, int, time.Duration) ([]*entities.Order, error) {
				if claims.Add(1) == 1 {
					return orders, nil
				}

				return nil, nil
			}).AnyTimes()
		processor.EXPECT().Process(gomock.Any(), gomock.Any()).DoAndReturn(
			func(context.Context, *entities.Order) error {
				mutex.Lock()
				defer mutex.Unlock()

				calls = append(calls, time.Since(started))
				if len(calls) == 1 {
					return errors.Wrap(entities.NewRateLimitError(time.Minute), "process")
				}

				return nil
			}).Times(3)

		worker, err := cases.NewWorker(processor, poolSettings(t, 1, 3), log)
		require.NoError(t, err)

		stop := run(t, worker)

		time.Sleep(59 * time.Second)
		synctest.Wait()
		assert.Equal(t, int32(1), claims.Load(), "no new batch during the pause")

		time.Sleep(10 * time.Second)
		stop()

		mutex.Lock()
		defer mutex.Unlock()

		assert.Equal(t, []time.Duration{0, time.Minute, time.Minute}, calls)
		assert.Greater(t, claims.Load(), int32(1))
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
			processor.EXPECT().Claim(gomock.Any(), gomock.Any(), gomock.Any()).Return(orders, nil),
			processor.EXPECT().Claim(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes(),
		)
		gomock.InOrder(
			processor.EXPECT().Process(gomock.Any(), orders[0]).Return(entities.ErrNotFound),
			processor.EXPECT().Process(gomock.Any(), orders[1]).Return(errBroken),
		)
		log.EXPECT().Error("claim orders", "error", errBroken.Error())
		log.EXPECT().Debug("order is not registered in accrual", "order", orderNumber)
		log.EXPECT().Warn("process order", "order", orderNumber, "error", errBroken.Error())

		worker, err := cases.NewWorker(processor, poolSettings(t, 1, 2), log)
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
		orders := pendingOrders(t, 5)

		processor.EXPECT().Claim(gomock.Any(), gomock.Any(), gomock.Any()).Return(orders, nil)
		gomock.InOrder(
			processor.EXPECT().Process(gomock.Any(), gomock.Any()).Return(entities.NewRateLimitError(time.Hour)),
			processor.EXPECT().Process(gomock.Any(), gomock.Any()).DoAndReturn(
				func(ctx context.Context, _ *entities.Order) error {
					<-ctx.Done()

					return ctx.Err()
				}).MaxTimes(1),
		)

		worker, err := cases.NewWorker(processor, poolSettings(t, 2, 5), noop.NewLogger())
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
