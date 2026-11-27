package service

import (
	"context"
	"math"
	"strings"
	"sync"
	"time"

	"example.com/order-service/internal/order"
)

type OrderService struct {
	statusMu   sync.Mutex
	repository order.Repository
}

func NewOrderService(repository order.Repository) *OrderService {
	return &OrderService{repository: repository}
}

func (s *OrderService) Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error) {
	// validate input, calculate total, set initial status and history,
	// then save the order through the repository interface.
	// return order.Order{}, order.ErrNotImplemented
	if len(input.Items) == 0 {
		return order.Order{}, order.ErrInvalidOrder
	}

	var total int64
	for _, item := range input.Items {
		if strings.TrimSpace(item.Name) == "" || item.Quantity <= 0 || item.Price <= 0 {
			return order.Order{}, order.ErrInvalidOrder
		}

		quantity := int64(item.Quantity)
		if item.Price > (math.MaxInt64-total)/quantity {
			return order.Order{}, order.ErrInvalidOrder
		}
		total += item.Price * quantity
	}

	now := time.Now().UTC()
	value := order.Order{
		Items:      input.Items,
		TotalPrice: total,
		Status:     order.StatusNew,
		CreatedAt:  now,
		History: []order.StatusChange{
			{Status: order.StatusNew, ChangedAt: now},
		},
	}

	return s.repository.Create(ctx, value)
}

func (s *OrderService) GetByID(ctx context.Context, id int64) (order.Order, error) {
	// implement the scenario through the repository interface.
	// return order.Order{}, order.ErrNotImplemented
	return s.repository.GetByID(ctx, id)
}

func (s *OrderService) List(ctx context.Context) ([]order.Order, error) {
	// implement the scenario through the repository interface.
	// return nil, order.ErrNotImplemented
	return s.repository.List(ctx)
}

func (s *OrderService) UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error) {
	// validate the requested transition, update current status and history,
	// then persist the changed order.
	// return order.Order{}, order.ErrNotImplemented
	s.statusMu.Lock()
	defer s.statusMu.Unlock()

	switch status {
	case order.StatusNew, order.StatusProcessing, order.StatusCompleted, order.StatusCancelled:
	default:
		return order.Order{}, order.ErrInvalidStatus
	}

	value, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return order.Order{}, err
	}

	var allowed bool
	switch value.Status {
	case order.StatusNew:
		allowed = status == order.StatusProcessing || status == order.StatusCancelled
	case order.StatusProcessing:
		allowed = status == order.StatusCompleted || status == order.StatusCancelled
	}

	if !allowed {
		return order.Order{}, order.ErrInvalidStatusTransition
	}

	value.Status = status
	value.History = append(value.History, order.StatusChange{
		Status:    status,
		ChangedAt: time.Now().UTC(),
	})

	return s.repository.Update(ctx, value)
}

func (s *OrderService) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	// return status changes in chronological order.
	// return nil, order.ErrNotImplemented
	value, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	return value.History, nil
}
