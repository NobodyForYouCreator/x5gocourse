CREATE TABLE orders (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    total_price bigint NOT NULL CHECK (total_price > 0),
    status text NOT NULL CHECK (status IN ('new', 'processing', 'completed', 'cancelled')),
    created_at timestamptz NOT NULL
);

CREATE TABLE order_items (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id bigint NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    name text NOT NULL CHECK (btrim(name) <> ''),
    quantity bigint NOT NULL CHECK (quantity > 0),
    price bigint NOT NULL CHECK (price > 0)
);

CREATE TABLE order_status_history (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id bigint NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    status text NOT NULL CHECK (status IN ('new', 'processing', 'completed', 'cancelled')),
    changed_at timestamptz NOT NULL
);

CREATE INDEX order_items_order_id_id_idx ON order_items (order_id, id);
CREATE INDEX order_status_history_order_id_id_idx ON order_status_history (order_id, id);
