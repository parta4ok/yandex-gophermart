package port_test

import (
	"github.com/parta4ok/yandex-gophermart/internal/cases"
	"github.com/parta4ok/yandex-gophermart/internal/port"
)

// Проверка на этапе компиляции: сервисы cases реализуют входные порты.
var _ port.AuthService = (*cases.AuthService)(nil)
var _ port.OrderService = (*cases.OrderService)(nil)
var _ port.BalanceService = (*cases.BalanceService)(nil)
