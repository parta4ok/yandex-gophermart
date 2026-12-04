package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

const (
	insertOrderQuery = `INSERT INTO orders (number, user_id, status, accrual, uploaded_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (number) DO NOTHING`

	selectOrderOwnerQuery = `SELECT user_id FROM orders WHERE number = $1`

	selectUserOrdersQuery = `SELECT number, user_id, status, accrual, uploaded_at
		FROM orders
		WHERE user_id = $1
		ORDER BY uploaded_at DESC, number`

	// Заказы выбираются отдельным подзапросом WITH: внутри IN (...) PostgreSQL
	// может выполнить подзапрос повторно и захватить больше limit строк.
	claimOrdersQuery = `WITH claimed AS (
			SELECT number
			FROM orders
			WHERE status IN ('NEW', 'PROCESSING') AND next_check_at <= now()
			ORDER BY next_check_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE orders
		SET next_check_at = now() + $2::interval
		FROM claimed
		WHERE orders.number = claimed.number
		RETURNING orders.number, orders.user_id, orders.status, orders.accrual, orders.uploaded_at`

	postponeOrderQuery = `UPDATE orders
		SET next_check_at = now() + $2::interval
		WHERE number = $1 AND status IN ('NEW', 'PROCESSING')`

	finishOrderQuery = `UPDATE orders
		SET status = $2, accrual = $3
		WHERE number = $1 AND status IN ('NEW', 'PROCESSING')
		RETURNING user_id`

	creditBalanceQuery = `UPDATE balances SET current = current + $2 WHERE user_id = $1`
)

// orderRow — строка таблицы заказов.
type orderRow struct {
	Number     string
	UserID     int64
	Status     string
	Accrual    *int64
	UploadedAt time.Time
}

// order восстанавливает сущность из строки таблицы.
func (r orderRow) order() (*entities.Order, error) {
	number, err := entities.NewOrderNumber(r.Number)
	if err != nil {
		return nil, errors.Wrap(err, "restore order")
	}

	order, err := entities.NewOrder(number, r.UserID, r.UploadedAt)
	if err != nil {
		return nil, errors.Wrap(err, "restore order")
	}

	var accrual entities.Money

	if r.Accrual != nil {
		accrual, err = entities.NewMoney(*r.Accrual)
		if err != nil {
			return nil, errors.Wrap(err, "restore order")
		}
	}

	if err = order.SetState(entities.OrderStatus(r.Status), accrual); err != nil {
		return nil, errors.Wrap(err, "restore order")
	}

	return order, nil
}

// AddOrder сохраняет новый заказ. Возвращает ошибку entities.ErrAlreadyExists,
// если номер уже загружен этим пользователем, и entities.ErrConflict, если
// другим.
func (s *Storage) AddOrder(ctx context.Context, order *entities.Order) error {
	if order == nil {
		return errors.Wrap(entities.ErrInvalidParam, "add order: order is nil")
	}

	if s.pool == nil {
		return errors.Wrap(errNotStarted, "add order")
	}

	number := order.Number().String()

	tag, err := s.pool.Exec(ctx, insertOrderQuery,
		number, order.UserID(), string(order.Status()), s.accrualValue(order.Accrual()), order.UploadedAt())
	if err != nil {
		return errors.Wrap(err, "add order: insert")
	}

	if tag.RowsAffected() == 1 {
		return nil
	}

	// Заказы не удаляются, поэтому владелец занятого номера всегда находится.
	var owner int64
	if err = s.pool.QueryRow(ctx, selectOrderOwnerQuery, number).Scan(&owner); err != nil {
		return errors.Wrap(err, "add order: find owner")
	}

	if owner == order.UserID() {
		return errors.Wrap(entities.ErrAlreadyExists, "add order: uploaded by the same user")
	}

	return errors.Wrap(entities.ErrConflict, "add order: uploaded by another user")
}

// OrdersByUser возвращает заказы пользователя от новых к старым.
func (s *Storage) OrdersByUser(ctx context.Context, userID int64) ([]*entities.Order, error) {
	orders, err := s.queryOrders(ctx, selectUserOrdersQuery, userID)
	if err != nil {
		return nil, errors.Wrap(err, "orders by user")
	}

	return orders, nil
}

// ClaimPending возвращает не больше limit незавершённых заказов, дольше всех
// ждущих опроса, и закрепляет их на время lease. Одновременные вызовы не
// получают один и тот же заказ.
func (s *Storage) ClaimPending(ctx context.Context, limit int, lease time.Duration) ([]*entities.Order, error) {
	orders, err := s.queryOrders(ctx, claimOrdersQuery, limit, lease)
	if err != nil {
		return nil, errors.Wrap(err, "claim pending orders")
	}

	return orders, nil
}

// Postpone назначает следующую выдачу незавершённого заказа не раньше чем через
// delay. Завершённый заказ не меняется.
func (s *Storage) Postpone(ctx context.Context, number entities.OrderNumber, delay time.Duration) error {
	if s.pool == nil {
		return errors.Wrap(errNotStarted, "postpone order")
	}

	if _, err := s.pool.Exec(ctx, postponeOrderQuery, number.String(), delay); err != nil {
		return errors.Wrap(err, "postpone order")
	}

	return nil
}

// SaveResult сохраняет статус и начисление заказа и в той же транзакции
// увеличивает счёт владельца. Заказ в окончательном статусе не меняется, поэтому
// баллы начисляются не более одного раза.
func (s *Storage) SaveResult(ctx context.Context, order *entities.Order) error {
	if order == nil {
		return errors.Wrap(entities.ErrInvalidParam, "save result: order is nil")
	}

	err := s.inTransaction(ctx, func(transaction pgx.Tx) error {
		var owner int64

		row := transaction.QueryRow(ctx, finishOrderQuery,
			order.Number().String(), string(order.Status()), s.accrualValue(order.Accrual()))

		err := row.Scan(&owner)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}

		if err != nil {
			return errors.Wrap(err, "update order")
		}

		if order.Status() != entities.OrderStatusProcessed || order.Accrual().IsZero() {
			return nil
		}

		if _, err = transaction.Exec(ctx, creditBalanceQuery, owner, order.Accrual().Kopecks()); err != nil {
			return errors.Wrap(err, "credit balance")
		}

		return nil
	})
	if err != nil {
		return errors.Wrap(err, "save result")
	}

	return nil
}

// queryOrders выполняет запрос, возвращающий строки заказов.
func (s *Storage) queryOrders(ctx context.Context, query string, args ...any) ([]*entities.Order, error) {
	if s.pool == nil {
		return nil, errNotStarted
	}

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, errors.Wrap(err, "query orders")
	}

	records, err := pgx.CollectRows(rows, pgx.RowToStructByPos[orderRow])
	if err != nil {
		return nil, errors.Wrap(err, "read orders")
	}

	orders := make([]*entities.Order, 0, len(records))

	for _, record := range records {
		order, err := record.order()
		if err != nil {
			return nil, err
		}

		orders = append(orders, order)
	}

	return orders, nil
}

// accrualValue возвращает значение столбца начисления: NULL, если начисления
// нет.
func (s *Storage) accrualValue(accrual entities.Money) *int64 {
	if accrual.IsZero() {
		return nil
	}

	kopecks := accrual.Kopecks()

	return &kopecks
}
