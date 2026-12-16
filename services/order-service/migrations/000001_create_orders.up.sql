CREATE SEQUENCE order_code_seq;

CREATE TABLE orders (
    id              UUID PRIMARY KEY,
    order_code      VARCHAR(30)  NOT NULL UNIQUE,
    user_id         BIGINT       NOT NULL,
    status          VARCHAR(20)  NOT NULL
                    CHECK (status IN ('PENDING', 'CONFIRMED', 'REJECTED', 'CANCELLED')),
    reject_reason   VARCHAR(50),
    total_amount    BIGINT       NOT NULL CHECK (total_amount >= 0),
    idempotency_key VARCHAR(100) NOT NULL,
    request_hash    CHAR(64)     NOT NULL,
    correlation_id  VARCHAR(64),
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT uq_orders_user_idempotency UNIQUE (user_id, idempotency_key)
);

CREATE INDEX idx_orders_user_created ON orders (user_id, created_at DESC);
CREATE INDEX idx_orders_pending      ON orders (created_at) WHERE status = 'PENDING';

CREATE TABLE order_items (
    id           UUID PRIMARY KEY,
    order_id     UUID         NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    product_id   BIGINT       NOT NULL,
    product_name VARCHAR(255) NOT NULL,
    unit_price   BIGINT       NOT NULL CHECK (unit_price >= 0),
    quantity     INTEGER      NOT NULL CHECK (quantity > 0),
    subtotal     BIGINT       NOT NULL CHECK (subtotal = unit_price * quantity),
    CONSTRAINT uq_order_items_product UNIQUE (order_id, product_id)
);
