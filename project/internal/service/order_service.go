package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"example.com/order-service/internal/order"
)

type OrderService struct {
	repository order.Repository
}

func NewOrderService(repository order.Repository) *OrderService {
	return &OrderService{repository: repository}
}

func (s *OrderService) Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error) {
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
	return s.repository.GetByID(ctx, id)
}

func (s *OrderService) List(ctx context.Context) ([]order.Order, error) {
	return s.repository.List(ctx)
}

func (s *OrderService) UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error) {
	switch status {
	case order.StatusNew, order.StatusProcessing, order.StatusCompleted, order.StatusCancelled:
	default:
		return order.Order{}, order.ErrInvalidStatus
	}

	for {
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

		previous := value.Status
		value.Status = status
		value.History = append(value.History, order.StatusChange{
			Status:    status,
			ChangedAt: time.Now().UTC(),
		})

		updated, err := s.repository.Update(ctx, value, previous)
		if !errors.Is(err, order.ErrStatusChanged) {
			return updated, err
		}
	}
}

func (s *OrderService) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	value, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	return value.History, nil
}
