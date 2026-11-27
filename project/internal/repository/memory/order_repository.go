package memory

import (
	"context"
	"slices"
	"sync"

	"example.com/order-service/internal/order"
)

type OrderRepository struct {
	mu     sync.Mutex
	items  []order.Order
	nextID int64
}

func NewOrderRepository() *OrderRepository {
	return &OrderRepository{
		items:  make([]order.Order, 0),
		nextID: 1,
	}
}

func (r *OrderRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	// assign an ID and store the order.
	// return order.Order{}, order.ErrNotImplemented
	r.mu.Lock()
	defer r.mu.Unlock()

	value.ID = r.nextID
	r.nextID++
	r.items = append(r.items, cloneOrder(value))
	return value, nil
}

func (r *OrderRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	// return ErrOrderNotFound when the order does not exist.
	// return order.Order{}, order.ErrNotImplemented
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, value := range r.items {
		if value.ID == id {
			return cloneOrder(value), nil
		}
	}
	return order.Order{}, order.ErrOrderNotFound
}

func (r *OrderRepository) List(_ context.Context) ([]order.Order, error) {
	// return all stored orders in creation order without exposing mutable internal state.
	// return nil, order.ErrNotImplemented
	r.mu.Lock()
	defer r.mu.Unlock()

	orders := make([]order.Order, len(r.items))
	for i, value := range r.items {
		orders[i] = cloneOrder(value)
	}
	return orders, nil
}

func (r *OrderRepository) Update(_ context.Context, value order.Order) (order.Order, error) {
	// replace an existing order or return ErrOrderNotFound.
	r.mu.Lock()
	defer r.mu.Unlock()

	for i, saved := range r.items {
		if saved.ID == value.ID {
			r.items[i] = cloneOrder(value)
			return value, nil
		}
	}
	return order.Order{}, order.ErrOrderNotFound
}

func cloneOrder(value order.Order) order.Order {
	value.Items = slices.Clone(value.Items)
	value.History = slices.Clone(value.History)
	return value
}
