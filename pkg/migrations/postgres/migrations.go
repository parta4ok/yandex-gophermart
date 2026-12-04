// Package postgres содержит миграции схемы PostgreSQL, встроенные в бинарный
// файл. Имена файлов соответствуют формату golang-migrate.
package postgres

import "embed"

// FS содержит файлы миграций в корне файловой системы.
//
//go:embed *.sql
var FS embed.FS
