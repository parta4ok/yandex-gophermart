package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pkg/errors"

	"github.com/parta4ok/yandex-gophermart/internal/entities"
)

const (
	selectBalanceQuery = `SELECT current, withdrawn FROM balances WHERE user_id = $1`

	insertWithdrawalQuery = `INSERT INTO withdrawals (order_number, user_id, sum, processed_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (order_number) DO NOTHING`

	// Условие current >= $2 перепроверяется после получения блокировки строки,
	// поэтому одновременные списания не уводят счёт в минус.
	debitBalanceQuery = `UPDATE balances
		SET current = current - $2, withdrawn = withdrawn + $2
		WHERE user_id = $1 AND current >= $2`

	selectUserWithdrawalsQuery = `SELECT order_number, user_id, sum, processed_at
		FROM withdrawals
		WHERE user_id = $1
		ORDER BY processed_at DESC, order_number`
)

// withdrawalRow — строка таблицы списаний.
type withdrawalRow struct {
	Number      string
	UserID      int64
	Sum         int64
	ProcessedAt time.Time
}

// withdrawal восстанавливает сущность из строки таблицы.
func (r withdrawalRow) withdrawal() (*entities.Withdrawal, error) {
	number, err := entities.NewOrderNumber(r.Number)
	if err != nil {
		return nil, errors.Wrap(err, "restore withdrawal")
	}

	sum, err := entities.NewMoney(r.Sum)
	if err != nil {
		return nil, errors.Wrap(err, "restore withdrawal")
	}

	withdrawal, err := entities.NewWithdrawal(number, r.UserID, sum, r.ProcessedAt)
	if err != nil {
		return nil, errors.Wrap(err, "restore withdrawal")
	}

	return withdrawal, nil
}

// Balance возвращает состояние счёта пользователя.
func (s *Storage) Balance(ctx context.Context, userID int64) (*entities.Balance, error) {
	if s.pool == nil {
		return nil, errors.Wrap(errNotStarted, "balance")
	}

	var currentKopecks, withdrawnKopecks int64

	err := s.pool.QueryRow(ctx, selectBalanceQuery, userID).Scan(&currentKopecks, &withdrawnKopecks)
	if err != nil {
		// Счёт создаётся вместе с пользователем, поэтому его отсутствие — сбой,
		// а не ожидаемый ответ entities.ErrNotFound.
		return nil, errors.Wrap(err, "balance: query")
	}

	current, err := entities.NewMoney(currentKopecks)
	if err != nil {
		return nil, errors.Wrap(err, "balance: restore")
	}

	withdrawn, err := entities.NewMoney(withdrawnKopecks)
	if err != nil {
		return nil, errors.Wrap(err, "balance: restore")
	}

	return entities.NewBalance(current, withdrawn), nil
}

// Withdraw в одной транзакции сохраняет списание и уменьшает счёт. Возвращает
// ошибку entities.ErrInvalidOrderNumber, если на номер уже есть списание, и
// entities.ErrInsufficientFunds, если баллов не хватает.
func (s *Storage) Withdraw(ctx context.Context, withdrawal *entities.Withdrawal) error {
	if withdrawal == nil {
		return errors.Wrap(entities.ErrInvalidParam, "withdraw: withdrawal is nil")
	}

	err := s.inTransaction(ctx, func(transaction pgx.Tx) error {
		sum := withdrawal.Sum().Kopecks()

		tag, err := transaction.Exec(ctx, insertWithdrawalQuery,
			withdrawal.Number().String(), withdrawal.UserID(), sum, withdrawal.ProcessedAt())
		if err != nil {
			return errors.Wrap(err, "insert withdrawal")
		}

		if tag.RowsAffected() == 0 {
			return errors.Wrap(entities.ErrInvalidOrderNumber, "order number is already used")
		}

		tag, err = transaction.Exec(ctx, debitBalanceQuery, withdrawal.UserID(), sum)
		if err != nil {
			return errors.Wrap(err, "debit balance")
		}

		if tag.RowsAffected() == 0 {
			return errors.Wrap(entities.ErrInsufficientFunds, "debit balance")
		}

		return nil
	})
	if err != nil {
		return errors.Wrap(err, "withdraw")
	}

	return nil
}

// WithdrawalsByUser возвращает списания пользователя от новых к старым.
func (s *Storage) WithdrawalsByUser(ctx context.Context, userID int64) ([]*entities.Withdrawal, error) {
	if s.pool == nil {
		return nil, errors.Wrap(errNotStarted, "withdrawals by user")
	}

	rows, err := s.pool.Query(ctx, selectUserWithdrawalsQuery, userID)
	if err != nil {
		return nil, errors.Wrap(err, "withdrawals by user: query")
	}

	records, err := pgx.CollectRows(rows, pgx.RowToStructByPos[withdrawalRow])
	if err != nil {
		return nil, errors.Wrap(err, "withdrawals by user: read")
	}

	withdrawals := make([]*entities.Withdrawal, 0, len(records))

	for _, record := range records {
		withdrawal, err := record.withdrawal()
		if err != nil {
			return nil, errors.Wrap(err, "withdrawals by user")
		}

		withdrawals = append(withdrawals, withdrawal)
	}

	return withdrawals, nil
}
