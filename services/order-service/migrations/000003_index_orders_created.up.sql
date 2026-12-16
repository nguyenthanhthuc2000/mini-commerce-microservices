-- Admin list, newest first. One statement per file: CONCURRENTLY cannot run in a transaction.
CREATE INDEX CONCURRENTLY idx_orders_created ON orders (created_at DESC, id DESC);
