package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	migrations "example.com/order-service/init"
	"example.com/order-service/internal/models"
	"example.com/order-service/services/orders/app/database/postgres"
	"example.com/order-service/services/orders/app/service"
)

func isolated(t *testing.T, ctx context.Context) string {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run real PostgreSQL checks")
	}
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	admin, err := postgres.Open(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { admin.Close() })
	name := fmt.Sprintf("orders_test_%d", time.Now().UnixNano())
	_, err = admin.ExecContext(ctx, "CREATE SCHEMA "+name)
	require.NoError(t, err)
	t.Cleanup(func() { _, err := admin.Exec("DROP SCHEMA " + name + " CASCADE"); require.NoError(t, err) })
	q := u.Query()
	q.Set("search_path", name)
	u.RawQuery = q.Encode()
	return u.String()
}

func TestPostgreSQL(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	dsn := isolated(t, ctx)
	open := func() *sql.DB {
		db, err := postgres.Open(ctx, dsn)
		require.NoError(t, err)
		t.Cleanup(func() { db.Close() })
		return db
	}
	db := open()
	for _, direction := range []string{"up", "down", "up", "up"} {
		require.NoError(t, migrations.Run(ctx, db, direction))
	}
	var receipts []int64
	s := service.NewWithReceipts(postgres.New(db, 3*time.Second), func(id int64) {
		receipts = append(receipts, id)
	})
	execute := func(q string) { t.Helper(); _, err := db.ExecContext(ctx, q); require.NoError(t, err) }
	count := func(table string) int {
		var n int
		require.NoError(t, db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n))
		return n
	}
	input := models.CreateOrderInput{Items: []models.Item{{Name: "Keyboard", Quantity: 2, Price: 500}, {Name: "Mouse", Quantity: 1, Price: 4}}}
	execute("ALTER TABLE order_history ADD CONSTRAINT fail_history CHECK (false) NOT VALID")
	_, err := s.Create(ctx, input)
	require.ErrorContains(t, err, "fail_history")
	require.Empty(t, receipts)
	for _, table := range []string{"orders", "order_items", "order_history"} {
		require.Zero(t, count(table))
	}
	execute("ALTER TABLE order_history DROP CONSTRAINT fail_history")
	v, err := s.Create(ctx, input)
	require.NoError(t, err)
	require.Equal(t, []int64{v.ID}, receipts)
	stored, err := s.GetByID(ctx, v.ID)
	require.NoError(t, err)
	require.Equal(t, v, stored)
	execute("ALTER TABLE order_history ADD CONSTRAINT fail_history CHECK (false) NOT VALID")
	_, err = s.UpdateStatus(ctx, v.ID, "processing")
	require.ErrorContains(t, err, "fail_history")
	old, err := s.GetByID(ctx, v.ID)
	require.NoError(t, err)
	require.Equal(t, models.StatusNew, old.Status)
	require.Equal(t, 1, count("order_history"))
	execute("ALTER TABLE order_history DROP CONSTRAINT fail_history")
	next, err := s.UpdateStatus(ctx, v.ID, "processing")
	require.NoError(t, err)
	require.NoError(t, db.Close())
	db = open()
	s = service.NewOrderService(postgres.New(db, 3*time.Second))
	after, err := s.GetByID(ctx, v.ID)
	require.NoError(t, err)
	require.Equal(t, next, after)
	require.Equal(t, input.Items, after.Items)
	require.EqualValues(t, 1004, after.TotalPrice)
	list, err := s.List(ctx)
	require.NoError(t, err)
	require.Equal(t, []models.Order{after}, list)
	h, err := s.History(ctx, v.ID)
	require.NoError(t, err)
	require.Len(t, h, 2)
	require.Equal(t, models.StatusNew, h[0].Status)
	require.Equal(t, models.StatusProcessing, h[1].Status)
	_, err = s.GetByID(ctx, v.ID+1)
	require.ErrorIs(t, err, models.ErrOrderNotFound)
	_, err = s.History(ctx, v.ID+1)
	require.ErrorIs(t, err, models.ErrOrderNotFound)
	_, err = s.UpdateStatus(ctx, v.ID+1, "cancelled")
	require.ErrorIs(t, err, models.ErrOrderNotFound)

	lock, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer lock.Rollback()
	_, err = lock.ExecContext(ctx, "SELECT id FROM orders WHERE id=$1 FOR UPDATE", v.ID)
	require.NoError(t, err)
	limited := service.NewOrderService(postgres.New(db, 150*time.Millisecond))
	_, err = limited.UpdateStatus(ctx, v.ID, "completed")
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NoError(t, lock.Rollback())
	cancelled, stop := context.WithCancel(ctx)
	stop()
	_, err = s.GetByID(cancelled, v.ID)
	require.ErrorIs(t, err, context.Canceled)

	results := make(chan error, 2)
	for _, to := range []models.Status{"completed", "cancelled"} {
		go func() { _, err := s.UpdateStatus(ctx, v.ID, to); results <- err }()
	}
	a, b := <-results, <-results
	require.True(t, a == nil && errors.Is(b, models.ErrInvalidStatusTransition) || b == nil && errors.Is(a, models.ErrInvalidStatusTransition), "a=%v b=%v", a, b)
	h, err = s.History(ctx, v.ID)
	require.NoError(t, err)
	require.Len(t, h, 3)
	final, err := s.GetByID(ctx, v.ID)
	require.NoError(t, err)
	require.Equal(t, final.Status, h[2].Status)
}
