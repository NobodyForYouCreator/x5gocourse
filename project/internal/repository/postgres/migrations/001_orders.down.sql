SELECT pg_advisory_xact_lock(502045);
DROP TABLE order_status_history, order_items, orders;
DELETE FROM order_schema_migrations WHERE version = 1;
