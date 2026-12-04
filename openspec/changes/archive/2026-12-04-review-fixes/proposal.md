# Proposal

## Why

Ревью итогового PR нашло три дефекта: клиент accrual принимает ответ с лишними данными, в журнал попадают параметры запроса, а заказ может быть выдан на опрос повторно, пока предыдущий запрос ещё выполняется. Их нужно исправить, чтобы сдать проект.

## What Changes

- Клиент accrual принимает только ответ из одного JSON-объекта допустимого размера.
- В журнал пишется путь запроса без параметров.
- Срок закрепления заказа за обработчиком отделён от паузы перед повторным опросом.

## Capabilities

### New Capabilities

Нет.

### Modified Capabilities

- `accrual-processing`: строгая проверка ответа и отсутствие одновременных опросов одного заказа.
- `service-runtime`: что именно из адреса запроса попадает в журнал.

## Impact

- `internal/adapter/accrual`, `toolkit/middleware`, `internal/port/http/public`, `internal/cases`, `internal/adapter/storage/postgres`, `internal/adapter/config`, `toolkit/config`.
- Интерфейсы `AccrualStorage`, `AccrualProcessor` и `WorkerPoolConfig` получают новые методы. Схема базы не меняется.

## Out of Scope

- Переход на Uber Fx.
- Растущая пауза для давно не завершающихся заказов.
- Работа нескольких экземпляров сервиса.
