package application_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/parta4ok/yandex-gophermart/pkg/application"
	"github.com/parta4ok/yandex-gophermart/pkg/application/mocks"
	"github.com/parta4ok/yandex-gophermart/toolkit/logger/noop"
)

var errBroken = errors.New("broken component")

// blocking настраивает службу, работающую до вызова Stop.
func blocking(service *mocks.MockStartStopper, stopErr error) (start, stop *gomock.Call) {
	stopped := make(chan struct{})

	start = service.EXPECT().Start(gomock.Any()).DoAndReturn(func(context.Context) error {
		<-stopped

		return nil
	})
	stop = service.EXPECT().Stop(gomock.Any()).DoAndReturn(func(context.Context) error {
		close(stopped)

		return stopErr
	})

	return start, stop
}

func newSupervisor(t *testing.T, resources, services []application.StartStopper) *application.Supervisor {
	t.Helper()

	supervisor, err := application.NewSupervisor(resources, services, time.Second, noop.NewLogger())
	require.NoError(t, err)

	return supervisor
}

func TestSupervisorOrder(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		controller := gomock.NewController(t)
		first := mocks.NewMockStartStopper(controller)
		second := mocks.NewMockStartStopper(controller)
		server := mocks.NewMockStartStopper(controller)
		worker := mocks.NewMockStartStopper(controller)

		firstStart := first.EXPECT().Start(gomock.Any()).Return(nil)
		secondStart := second.EXPECT().Start(gomock.Any()).Return(nil).After(firstStart)
		serverStart, serverStop := blocking(server, nil)
		workerStart, workerStop := blocking(worker, nil)
		serverStart.After(secondStart)
		workerStart.After(secondStart)
		secondStop := second.EXPECT().Stop(gomock.Any()).Return(nil).After(serverStop).After(workerStop)
		first.EXPECT().Stop(gomock.Any()).Return(nil).After(secondStop)

		supervisor := newSupervisor(t,
			[]application.StartStopper{first, second}, []application.StartStopper{server, worker})
		ctx, cancel := context.WithCancel(t.Context())
		finished := make(chan error, 1)

		go func() { finished <- supervisor.Run(ctx) }()

		synctest.Wait()
		cancel()

		require.NoError(t, <-finished)
	})
}

func TestSupervisorStopsAllWhenServiceFails(t *testing.T) {
	t.Parallel()

	controller := gomock.NewController(t)
	resource := mocks.NewMockStartStopper(controller)
	failing := mocks.NewMockStartStopper(controller)
	working := mocks.NewMockStartStopper(controller)

	resource.EXPECT().Start(gomock.Any()).Return(nil)
	resource.EXPECT().Stop(gomock.Any()).Return(errBroken)
	failing.EXPECT().Start(gomock.Any()).Return(errors.New("address is busy"))
	failing.EXPECT().Stop(gomock.Any()).Return(nil)
	blocking(working, nil)

	err := newSupervisor(t, []application.StartStopper{resource},
		[]application.StartStopper{failing, working}).Run(t.Context())

	require.ErrorContains(t, err, "address is busy")
	require.ErrorIs(t, err, errBroken)
}

func TestSupervisorDoesNotStartServicesWithoutResources(t *testing.T) {
	t.Parallel()

	controller := gomock.NewController(t)
	first := mocks.NewMockStartStopper(controller)
	second := mocks.NewMockStartStopper(controller)
	service := mocks.NewMockStartStopper(controller)

	first.EXPECT().Start(gomock.Any()).Return(nil)
	second.EXPECT().Start(gomock.Any()).Return(errBroken)
	first.EXPECT().Stop(gomock.Any()).Return(nil)

	err := newSupervisor(t, []application.StartStopper{first, second},
		[]application.StartStopper{service}).Run(t.Context())

	require.ErrorIs(t, err, errBroken)
}

func TestSupervisorHonoursSharedDeadline(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		controller := gomock.NewController(t)
		resource := mocks.NewMockStartStopper(controller)
		stuck := mocks.NewMockStartStopper(controller)
		release := make(chan struct{})

		resource.EXPECT().Start(gomock.Any()).Return(nil)
		resource.EXPECT().Stop(gomock.Any()).DoAndReturn(func(ctx context.Context) error {
			return ctx.Err()
		})
		stuck.EXPECT().Start(gomock.Any()).DoAndReturn(func(context.Context) error {
			<-release

			return nil
		})
		stuck.EXPECT().Stop(gomock.Any()).DoAndReturn(func(ctx context.Context) error {
			<-ctx.Done()

			return ctx.Err()
		})

		supervisor := newSupervisor(t, []application.StartStopper{resource}, []application.StartStopper{stuck})
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		started := time.Now()

		require.ErrorIs(t, supervisor.Run(ctx), context.DeadlineExceeded)
		assert.Equal(t, time.Second, time.Since(started))

		close(release)
	})
}

func TestNewSupervisorRejectsInvalidParameters(t *testing.T) {
	t.Parallel()

	service := []application.StartStopper{mocks.NewMockStartStopper(gomock.NewController(t))}
	missing := []application.StartStopper{nil}

	_, err := application.NewSupervisor(nil, nil, time.Second, noop.NewLogger())
	require.ErrorIs(t, err, application.ErrInvalidParam)

	_, err = application.NewSupervisor(nil, service, 0, noop.NewLogger())
	require.ErrorIs(t, err, application.ErrInvalidParam)

	_, err = application.NewSupervisor(nil, service, time.Second, nil)
	require.ErrorIs(t, err, application.ErrInvalidParam)

	_, err = application.NewSupervisor(missing, service, time.Second, noop.NewLogger())
	require.ErrorIs(t, err, application.ErrInvalidParam)
}
