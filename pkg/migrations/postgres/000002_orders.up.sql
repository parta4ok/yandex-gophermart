CREATE TABLE orders (
    number        TEXT PRIMARY KEY,
    user_id       BIGINT      NOT NULL REFERENCES users (id),
    status        TEXT        NOT NULL CHECK (status IN ('NEW', 'PROCESSING', 'INVALID', 'PROCESSED')),
    accrual       BIGINT CHECK (accrual >= 0),
    uploaded_at   TIMESTAMPTZ NOT NULL,
    next_check_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX orders_user_uploaded_idx ON orders (user_id, uploaded_at DESC);

CREATE INDEX orders_pending_idx ON orders (next_check_at) WHERE status IN ('NEW', 'PROCESSING');
