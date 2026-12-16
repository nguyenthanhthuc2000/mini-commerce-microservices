-- Admin list filtered by status
CREATE INDEX CONCURRENTLY idx_orders_status_created ON orders (status, created_at DESC, id DESC);
