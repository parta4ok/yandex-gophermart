package application

import "context"

//go:generate go tool mockgen -source=component.go -destination=mocks/component.go -package=mocks

// StartStopper — компонент с управляемым жизненным циклом.
type StartStopper interface {
	// Start запускает компонент. Ресурс возвращает управление, когда готов к
	// работе, а служба блокируется до остановки.
	Start(ctx context.Context) error
	// Stop останавливает компонент не дольше, чем позволяет ctx.
	Stop(ctx context.Context) error
}
