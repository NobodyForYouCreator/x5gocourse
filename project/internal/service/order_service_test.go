package service_test

import (
	"context"
	"math"
	"testing"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

// func TestOrderService(t *testing.T) {
// 	t.Skip("TODO: replace this placeholder with table-driven unit tests")
// }

type fakeRepository struct {
	saved order.Order
}

func (r *fakeRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	value.ID = 1
	r.saved = value
	return value, nil
}

func (r *fakeRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	if r.saved.ID == 0 || r.saved.ID != id {
		return order.Order{}, order.ErrOrderNotFound
	}
	return r.saved, nil
}

func (r *fakeRepository) List(_ context.Context) ([]order.Order, error) {
	return []order.Order{r.saved}, nil
}

func (r *fakeRepository) Update(_ context.Context, value order.Order) (order.Order, error) {
	r.saved = value
	return value, nil
}

func TestCreateAndRead(t *testing.T) {
	ctx := context.Background()
	svc := service.NewOrderService(&fakeRepository{})
	input := order.CreateOrderInput{Items: []order.Item{
		{Name: "Keyboard", Quantity: 2, Price: 500},
		{Name: "Mouse", Quantity: 3, Price: 100},
	}}

	created, err := svc.Create(ctx, input)
	require.NoError(t, err)
	require.Equal(t, int64(1300), created.TotalPrice)
	require.Equal(t, order.StatusNew, created.Status)
	require.False(t, created.CreatedAt.IsZero())
	require.Equal(t, []order.StatusChange{
		{Status: order.StatusNew, ChangedAt: created.CreatedAt},
	}, created.History)

	got, err := svc.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, created, got)

	list, err := svc.List(ctx)
	require.NoError(t, err)
	require.Equal(t, []order.Order{created}, list)

	_, err = svc.GetByID(ctx, 99)
	require.ErrorIs(t, err, order.ErrOrderNotFound)
}

func TestInvalidOrder(t *testing.T) {
	tests := []struct {
		name  string
		items []order.Item
	}{
		{"no items", nil},
		{"empty name", []order.Item{{Name: "", Quantity: 1, Price: 100}}},
		{"zero quantity", []order.Item{{Name: "Mouse", Quantity: 0, Price: 100}}},
		{"negative quantity", []order.Item{{Name: "Mouse", Quantity: -1, Price: 100}}},
		{"zero price", []order.Item{{Name: "Mouse", Quantity: 1, Price: 0}}},
		{"negative price", []order.Item{{Name: "Mouse", Quantity: 1, Price: -100}}},
		{"price overflow", []order.Item{{Name: "Mouse", Quantity: 2, Price: math.MaxInt64}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{}
			svc := service.NewOrderService(repo)
			_, err := svc.Create(context.Background(), order.CreateOrderInput{Items: tt.items})
			require.ErrorIs(t, err, order.ErrInvalidOrder)
			require.Zero(t, repo.saved.ID)
		})
	}
}

func TestUpdateStatus(t *testing.T) {
	tests := []struct {
		from order.Status
		to   order.Status
		err  error
	}{
		{"new", "processing", nil},
		{"new", "cancelled", nil},
		{"processing", "completed", nil},
		{"processing", "cancelled", nil},
		{"new", "completed", order.ErrInvalidStatusTransition},
		{"completed", "cancelled", order.ErrInvalidStatusTransition},
		{"cancelled", "processing", order.ErrInvalidStatusTransition},
		{"new", "paid", order.ErrInvalidStatus},
	}
	ctx := context.Background()

	for _, tt := range tests {
		t.Run(string(tt.from)+" to "+string(tt.to), func(t *testing.T) {
			initial := order.Order{ID: 1, Status: tt.from}
			repo := &fakeRepository{saved: initial}
			svc := service.NewOrderService(repo)

			got, err := svc.UpdateStatus(ctx, 1, tt.to)
			if tt.err != nil {
				require.ErrorIs(t, err, tt.err)
				require.Equal(t, initial, repo.saved)
				return
			}

			require.NoError(t, err)
			require.Equal(t, tt.to, got.Status)
			require.Equal(t, got, repo.saved)
		})
	}
}

func TestHistory(t *testing.T) {
	ctx := context.Background()
	svc := service.NewOrderService(&fakeRepository{})
	created, err := svc.Create(ctx, order.CreateOrderInput{Items: []order.Item{
		{Name: "Mouse", Quantity: 1, Price: 100},
	}})
	require.NoError(t, err)

	_, err = svc.UpdateStatus(ctx, created.ID, order.StatusProcessing)
	require.NoError(t, err)
	_, err = svc.UpdateStatus(ctx, created.ID, order.StatusCompleted)
	require.NoError(t, err)

	history, err := svc.History(ctx, created.ID)
	require.NoError(t, err)
	require.Len(t, history, 3)
	require.Equal(t, order.StatusNew, history[0].Status)
	require.Equal(t, order.StatusProcessing, history[1].Status)
	require.Equal(t, order.StatusCompleted, history[2].Status)
	for i := 1; i < len(history); i++ {
		require.False(t, history[i].ChangedAt.Before(history[i-1].ChangedAt))
	}
}
