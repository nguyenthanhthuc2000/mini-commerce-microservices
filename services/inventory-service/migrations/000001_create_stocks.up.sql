CREATE TABLE stocks (
    product_id         BIGINT      PRIMARY KEY,
    available_quantity INTEGER     NOT NULL DEFAULT 0,
    reserved_quantity  INTEGER     NOT NULL DEFAULT 0,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_stock_non_negative
        CHECK (available_quantity >= 0 AND reserved_quantity >= 0)
);

-- Append-only: never UPDATE or DELETE rows; fix mistakes with a new row
CREATE TABLE stock_adjustments (
    id         UUID PRIMARY KEY,
    product_id BIGINT       NOT NULL REFERENCES stocks(product_id),
    delta      INTEGER      NOT NULL CHECK (delta <> 0),
    reason     VARCHAR(255) NOT NULL,
    created_by BIGINT       NOT NULL,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX idx_stock_adjustments_product ON stock_adjustments (product_id, created_at);

CREATE TABLE inventory_reservations (
    id         UUID PRIMARY KEY,
    order_id   UUID        NOT NULL,
    product_id BIGINT      NOT NULL,
    quantity   INTEGER     NOT NULL CHECK (quantity > 0),
    status     VARCHAR(20) NOT NULL CHECK (status IN ('RESERVED', 'RELEASED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_reservation_order_product UNIQUE (order_id, product_id)
);

CREATE INDEX idx_reservations_product_status ON inventory_reservations (product_id, status);

-- Tombstones: a late order.created for one of these orders must not reserve
CREATE TABLE cancelled_orders (
    order_id     UUID PRIMARY KEY,
    cancelled_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
