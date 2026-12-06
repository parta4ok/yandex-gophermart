// Command gophermart запускает накопительную систему лояльности «Гофермарт».
//
// Адрес запуска, базу данных и систему расчёта начислений задают флаги -a, -d,
// -r или переменные окружения RUN_ADDRESS, DATABASE_URI,
// ACCRUAL_SYSTEM_ADDRESS. Сервис останавливается по сигналам SIGINT и SIGTERM.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/parta4ok/yandex-gophermart/pkg/application"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	service, err := application.New(os.Args[1:], os.Environ())
	if err == nil {
		err = service.Run(ctx)
	}

	stop()

	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
