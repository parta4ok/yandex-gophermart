package application

import (
	"context"
	stderrors "errors"
	"sync"
	"time"

	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/toolkit/logger"
)

// ErrInvalidParam означает недопустимый параметр при создании компонента
// приложения.
var ErrInvalidParam = errors.New("invalid application parameter")

// Supervisor запускает и останавливает компоненты приложения. Ресурсы
// запускаются по очереди до служб и останавливаются после них в обратном
// порядке; службы работают и останавливаются одновременно. На всю остановку
// отводится общий срок.
type Supervisor struct {
	resources []StartStopper
	services  []StartStopper
	timeout   time.Duration
	log       logger.Logger
}

// NewSupervisor создаёт Supervisor. Возвращает ошибку ErrInvalidParam, если нет
// ни одной службы, какой-либо компонент или логгер не задан или срок остановки
// не положителен.
func NewSupervisor(
	resources, services []StartStopper,
	timeout time.Duration,
	log logger.Logger,
) (*Supervisor, error) {
	if len(services) == 0 || timeout <= 0 || log == nil {
		return nil, errors.Wrap(ErrInvalidParam, "new supervisor")
	}

	for _, components := range [][]StartStopper{resources, services} {
		for _, component := range components {
			if component == nil {
				return nil, errors.Wrap(ErrInvalidParam, "new supervisor: component is nil")
			}
		}
	}

	return &Supervisor{resources: resources, services: services, timeout: timeout, log: log}, nil
}

// Run запускает компоненты и блокируется, пока не отменён ctx или не завершится
// любая служба, после чего останавливает все. Возвращает ошибки запуска, работы
// и остановки.
func (s *Supervisor) Run(ctx context.Context) error {
	for index, resource := range s.resources {
		if err := resource.Start(ctx); err != nil {
			return stderrors.Join(errors.Wrap(err, "run: start resource"), s.shutdown(ctx, nil, s.resources[:index]))
		}
	}

	var running sync.WaitGroup

	finished := make(chan error, len(s.services))

	for _, service := range s.services {
		running.Go(func() { finished <- service.Start(ctx) })
	}

	var failure error

	select {
	case <-ctx.Done():
		s.log.Info("shutting down")
	case err := <-finished:
		if err != nil {
			failure = errors.Wrap(err, "run: service failed")
			s.log.Error("service failed, shutting down", "error", err.Error())
		}
	}

	stopped := s.shutdown(ctx, &running, s.resources)

	return stderrors.Join(failure, stopped)
}

// shutdown останавливает службы, дожидается их завершения и останавливает
// ресурсы в обратном порядке. Если running равен nil, службы не запускались.
func (s *Supervisor) shutdown(ctx context.Context, running *sync.WaitGroup, resources []StartStopper) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.timeout)
	defer cancel()

	var failures []error

	if running != nil {
		failures = append(failures, s.stopServices(ctx, running))
	}

	for index := len(resources) - 1; index >= 0; index-- {
		if err := resources[index].Stop(ctx); err != nil {
			failures = append(failures, errors.Wrap(err, "stop resource"))
		}
	}

	return stderrors.Join(failures...)
}

// stopServices одновременно останавливает службы и дожидается их завершения.
func (s *Supervisor) stopServices(ctx context.Context, running *sync.WaitGroup) error {
	var stopping sync.WaitGroup

	failures := make([]error, len(s.services))

	for index, service := range s.services {
		stopping.Go(func() {
			if err := service.Stop(ctx); err != nil {
				failures[index] = errors.Wrap(err, "stop service")
			}
		})
	}

	stopping.Wait()

	finished := make(chan struct{})

	go func() {
		defer close(finished)

		running.Wait()
	}()

	select {
	case <-finished:
	case <-ctx.Done():
		failures = append(failures, errors.Wrap(ctx.Err(), "wait for services"))
	}

	return stderrors.Join(failures...)
}
