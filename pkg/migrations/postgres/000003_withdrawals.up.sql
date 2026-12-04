CREATE TABLE withdrawals (
    order_number TEXT PRIMARY KEY,
    user_id      BIGINT      NOT NULL REFERENCES users (id),
    sum          BIGINT      NOT NULL CHECK (sum > 0),
    processed_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX withdrawals_user_processed_idx ON withdrawals (user_id, processed_at DESC);
