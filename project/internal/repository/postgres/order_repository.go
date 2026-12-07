package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"example.com/order-service/internal/order"
	_ "github.com/lib/pq"
)

type OrderRepository struct {
	db *sql.DB
}

func NewOrderRepository(db *sql.DB) *OrderRepository {
	return &OrderRepository{db: db}
}

func (r *OrderRepository) Create(ctx context.Context, value order.Order) (order.Order, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return order.Order{}, err
	}
	defer tx.Rollback()

	err = tx.QueryRowContext(ctx, `
		INSERT INTO orders (total_price, status, created_at) VALUES ($1, $2, $3)
		RETURNING id, created_at
	`, value.TotalPrice, value.Status, value.CreatedAt).Scan(&value.ID, &value.CreatedAt)
	if err != nil {
		return order.Order{}, err
	}
	for _, item := range value.Items {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO order_items (order_id, name, quantity, price) VALUES ($1, $2, $3, $4)
		`, value.ID, item.Name, item.Quantity, item.Price); err != nil {
			return order.Order{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO order_status_history (order_id, status, changed_at) VALUES ($1, $2, $3)
	`, value.ID, value.Status, value.CreatedAt); err != nil {
		return order.Order{}, err
	}
	if err := tx.Commit(); err != nil {
		return order.Order{}, err
	}
	value.CreatedAt = value.CreatedAt.UTC()
	value.History = []order.StatusChange{{Status: value.Status, ChangedAt: value.CreatedAt}}
	return value, nil
}

const selectOrders = `
	SELECT o.id, o.total_price, o.status, o.created_at,
		COALESCE((SELECT jsonb_agg(jsonb_build_object(
			'name', i.name, 'quantity', i.quantity, 'price', i.price
		) ORDER BY i.id) FROM order_items i WHERE i.order_id = o.id), '[]'),
		COALESCE((SELECT jsonb_agg(jsonb_build_object(
			'status', h.status, 'changed_at', h.changed_at
		) ORDER BY h.id) FROM order_status_history h WHERE h.order_id = o.id), '[]')
	FROM orders o
`

func scanOrder(row interface{ Scan(...any) error }) (order.Order, error) {
	var value order.Order
	var items, history []byte
	if err := row.Scan(&value.ID, &value.TotalPrice, &value.Status, &value.CreatedAt, &items, &history); err != nil {
		return order.Order{}, err
	}
	if err := json.Unmarshal(items, &value.Items); err != nil {
		return order.Order{}, err
	}
	if err := json.Unmarshal(history, &value.History); err != nil {
		return order.Order{}, err
	}
	value.CreatedAt = value.CreatedAt.UTC()
	for i := range value.History {
		value.History[i].ChangedAt = value.History[i].ChangedAt.UTC()
	}
	return value, nil
}

func (r *OrderRepository) GetByID(ctx context.Context, id int64) (order.Order, error) {
	value, err := scanOrder(r.db.QueryRowContext(ctx, selectOrders+` WHERE o.id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return order.Order{}, order.ErrOrderNotFound
	}
	return value, err
}

func (r *OrderRepository) List(ctx context.Context) ([]order.Order, error) {
	rows, err := r.db.QueryContext(ctx, selectOrders+` ORDER BY o.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	values := make([]order.Order, 0)
	for rows.Next() {
		value, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func (r *OrderRepository) Update(ctx context.Context, value order.Order, previous order.Status) (order.Order, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return order.Order{}, err
	}
	defer tx.Rollback()

	var id int64
	err = tx.QueryRowContext(ctx, `
		UPDATE orders SET status = $1 WHERE id = $2 AND status = $3 RETURNING id
	`, value.Status, value.ID, previous).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return order.Order{}, order.ErrStatusChanged
	}
	if err != nil {
		return order.Order{}, err
	}

	change := &value.History[len(value.History)-1]
	err = tx.QueryRowContext(ctx, `
		INSERT INTO order_status_history (order_id, status, changed_at) VALUES ($1, $2, $3)
		RETURNING changed_at
	`, value.ID, value.Status, change.ChangedAt).Scan(&change.ChangedAt)
	if err != nil {
		return order.Order{}, err
	}
	if err := tx.Commit(); err != nil {
		return order.Order{}, err
	}
	change.ChangedAt = change.ChangedAt.UTC()
	return value, nil
}
