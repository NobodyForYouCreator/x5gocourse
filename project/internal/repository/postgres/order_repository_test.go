package postgres_test

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/postgres"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

func TestPostgreSQL(t *testing.T) {
	db, dsn := testDatabase(t)
	ctx := context.Background()
	require.NoError(t, postgres.Migrate(ctx, db))

	repo := postgres.NewOrderRepository(db)
	svc := service.NewOrderService(repo)
	values, err := repo.List(ctx)
	require.NoError(t, err)
	require.NotNil(t, values)
	require.Empty(t, values)

	items := []order.Item{{Name: "Mouse", Quantity: 2, Price: 400}, {Name: "Keyboard", Quantity: 1, Price: 500}}

	t.Run("rollback on item error", func(t *testing.T) {
		_, err := repo.Create(ctx, order.Order{
			Items:      []order.Item{items[0], {Name: "invalid", Quantity: 0, Price: 10}},
			Status:     order.StatusNew,
			TotalPrice: 800,
			CreatedAt:  time.Now(),
		})
		require.Error(t, err)
		for _, query := range []string{
			"SELECT count(*) FROM orders",
			"SELECT count(*) FROM order_items",
			"SELECT count(*) FROM order_status_history",
		} {
			var count int
			require.NoError(t, db.QueryRowContext(ctx, query).Scan(&count))
			require.Zero(t, count)
		}
	})

	created, err := svc.Create(ctx, order.CreateOrderInput{Items: items})
	require.NoError(t, err)
	require.Equal(t, int64(1300), created.TotalPrice)

	t.Run("rollback on history error", func(t *testing.T) {
		_, err := db.ExecContext(ctx, `
			ALTER TABLE order_status_history ADD CONSTRAINT test_reject_processing CHECK (status <> 'processing')
		`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := db.ExecContext(ctx, `ALTER TABLE order_status_history DROP CONSTRAINT test_reject_processing`)
			require.NoError(t, err)
		})

		_, err = svc.UpdateStatus(ctx, created.ID, order.StatusProcessing)
		require.Error(t, err)
		saved, err := repo.GetByID(ctx, created.ID)
		require.NoError(t, err)
		require.Equal(t, order.StatusNew, saved.Status)
		require.Len(t, saved.History, 1)
	})

	t.Run("competing status updates", func(t *testing.T) {
		results := make(chan error, 2)
		for i := 0; i < 2; i++ {
			go func() {
				instance := service.NewOrderService(repo)
				_, err := instance.UpdateStatus(ctx, created.ID, order.StatusProcessing)
				results <- err
			}()
		}
		first, second := <-results, <-results
		if first == nil {
			first, second = second, first
		}
		require.ErrorIs(t, first, order.ErrInvalidStatusTransition)
		require.NoError(t, second)
	})

	t.Run("migration rerun and new connection", func(t *testing.T) {
		reopened, err := sql.Open("postgres", dsn)
		require.NoError(t, err)
		defer reopened.Close()
		require.NoError(t, postgres.Migrate(ctx, reopened))

		values, err := postgres.NewOrderRepository(reopened).List(ctx)
		require.NoError(t, err)
		require.Len(t, values, 1)
		got := values[0]
		require.Equal(t, created.ID, got.ID)
		require.Equal(t, items, got.Items)
		require.Equal(t, created.TotalPrice, got.TotalPrice)
		require.Equal(t, created.CreatedAt, got.CreatedAt)
		require.Equal(t, order.StatusProcessing, got.Status)
		require.Len(t, got.History, 2)
		require.Equal(t, order.StatusNew, got.History[0].Status)
		require.Equal(t, created.CreatedAt, got.History[0].ChangedAt)
		require.Equal(t, order.StatusProcessing, got.History[1].Status)
		require.False(t, got.History[1].ChangedAt.Before(got.History[0].ChangedAt))
	})

	_, err = repo.GetByID(ctx, -1)
	require.ErrorIs(t, err, order.ErrOrderNotFound)

	t.Run("SQL respects deadline while waiting on a locked order", func(t *testing.T) {
		tx, err := db.BeginTx(ctx, nil)
		require.NoError(t, err)
		defer tx.Rollback()
		_, err = tx.ExecContext(ctx, `SELECT id FROM orders WHERE id = $1 FOR UPDATE`, created.ID)
		require.NoError(t, err)

		timeout, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		defer cancel()
		_, err = svc.UpdateStatus(timeout, created.ID, order.StatusCompleted)
		require.Error(t, err)
		require.ErrorIs(t, timeout.Err(), context.DeadlineExceeded)
		saved, err := repo.GetByID(ctx, created.ID)
		require.NoError(t, err)
		require.Equal(t, order.StatusProcessing, saved.Status)
		require.Len(t, saved.History, 2)
	})
}

func TestMigrateDownAndUp(t *testing.T) {
	db, _ := testDatabase(t)
	ctx := context.Background()
	require.NoError(t, postgres.Migrate(ctx, db))

	down, err := os.ReadFile("migrations/001_orders.down.sql")
	require.NoError(t, err)
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, string(down))
	require.NoError(t, err)
	require.NoError(t, tx.Commit())

	var dropped bool
	require.NoError(t, db.QueryRowContext(ctx, `
		SELECT to_regclass('orders') IS NULL
		   AND to_regclass('order_items') IS NULL
		   AND to_regclass('order_status_history') IS NULL
	`).Scan(&dropped))
	require.True(t, dropped)

	require.NoError(t, postgres.Migrate(ctx, db))
	values, err := postgres.NewOrderRepository(db).List(ctx)
	require.NoError(t, err)
	require.Empty(t, values)
}

func testDatabase(t *testing.T) (*sql.DB, string) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	base, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { base.Close() })

	schema := "order_test_" + strconv.FormatInt(time.Now().UnixNano(), 10)
	_, err = base.Exec(`CREATE SCHEMA "` + schema + `"`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := base.Exec(`DROP SCHEMA "` + schema + `" CASCADE`)
		require.NoError(t, err)
	})

	address, err := url.Parse(dsn)
	require.NoError(t, err)
	params := address.Query()
	params.Set("search_path", schema)
	params.Set("timezone", "Europe/Moscow")
	address.RawQuery = params.Encode()
	db, err := sql.Open("postgres", address.String())
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return db, address.String()
}
