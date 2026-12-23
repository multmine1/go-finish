package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"example.com/order-service/internal/models"
)

func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	if dsn == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(12)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(30 * time.Minute)
	ping, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err = db.PingContext(ping); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}

type Store struct {
	db      *sql.DB
	timeout time.Duration
}

func New(db *sql.DB, timeout time.Duration) *Store { return &Store{db, timeout} }

var _ models.Repository = (*Store)(nil)

func (s *Store) transaction(ctx context.Context, fn func(context.Context, *sql.Tx) (models.Order, error)) (models.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return models.Order{}, err
	}
	defer tx.Rollback()
	v, err := fn(ctx, tx)
	if err != nil {
		return models.Order{}, err
	}
	if err = tx.Commit(); err != nil {
		return models.Order{}, fmt.Errorf("commit: %w", err)
	}
	return v, nil
}

func appendEvent(ctx context.Context, tx *sql.Tx, id int64, e models.StatusChange) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO order_history(order_id,status,changed_at) VALUES ($1,$2,$3)", id, e.Status, e.ChangedAt)
	if err != nil {
		return fmt.Errorf("append history: %w", err)
	}
	return nil
}

func (s *Store) Create(ctx context.Context, order models.Order) (models.Order, error) {
	const insertOrder = `INSERT INTO orders(status, total_price, created_at)
 VALUES ($1, $2, $3) RETURNING id`
	const insertItem = `INSERT INTO order_items(order_id, position, name, quantity, price)
 VALUES ($1, $2, $3, $4, $5)`
	return s.transaction(ctx, func(ctx context.Context, tx *sql.Tx) (models.Order, error) {
		err := tx.QueryRowContext(ctx, insertOrder, order.Status, order.TotalPrice, order.CreatedAt).Scan(&order.ID)
		if err != nil {
			return models.Order{}, fmt.Errorf("insert order: %w", err)
		}
		for i, item := range order.Items {
			_, err = tx.ExecContext(ctx, insertItem, order.ID, i, item.Name, item.Quantity, item.Price)
			if err != nil {
				return models.Order{}, fmt.Errorf("insert order item %d: %w", i, err)
			}
		}
		first := models.StatusChange{Status: order.Status, ChangedAt: order.CreatedAt}
		return order, appendEvent(ctx, tx, order.ID, first)
	})
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readOrders(ctx context.Context, q queryer, id *int64) ([]models.Order, error) {
	query := `SELECT o.id,o.status,o.total_price,o.created_at,i.name,i.quantity,i.price
    FROM orders o JOIN order_items i ON i.order_id=o.id`
	var args []any
	if id != nil {
		query += " WHERE o.id=$1"
		args = append(args, *id)
	}
	rows, err := q.QueryContext(ctx, query+" ORDER BY o.id,i.position", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]models.Order, 0)
	for rows.Next() {
		var order models.Order
		var item models.Item
		if err := rows.Scan(&order.ID, &order.Status, &order.TotalPrice, &order.CreatedAt, &item.Name, &item.Quantity, &item.Price); err != nil {
			return nil, err
		}
		if len(list) == 0 || list[len(list)-1].ID != order.ID {
			order.CreatedAt = order.CreatedAt.UTC()
			list = append(list, order)
		}
		last := &list[len(list)-1]
		last.Items = append(last.Items, item)
	}
	return list, rows.Err()
}

func readOrder(ctx context.Context, q queryer, id int64) (models.Order, error) {
	list, err := readOrders(ctx, q, &id)
	if err != nil {
		return models.Order{}, err
	}
	if len(list) == 0 {
		return models.Order{}, models.ErrOrderNotFound
	}
	return list[0], nil
}

func (s *Store) GetByID(ctx context.Context, id int64) (models.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	return readOrder(ctx, s.db, id)
}

func (s *Store) List(ctx context.Context) ([]models.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	return readOrders(ctx, s.db, nil)
}

func (s *Store) Update(ctx context.Context, id int64, change models.Change) (models.Order, error) {
	return s.transaction(ctx, func(ctx context.Context, tx *sql.Tx) (models.Order, error) {
		var current models.Status
		err := tx.QueryRowContext(ctx, "SELECT status FROM orders WHERE id=$1 FOR UPDATE", id).Scan(&current)
		if errors.Is(err, sql.ErrNoRows) {
			return models.Order{}, models.ErrOrderNotFound
		}
		if err != nil {
			return models.Order{}, err
		}
		event, err := change(current)
		if err != nil {
			return models.Order{}, err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE orders SET status=$1 WHERE id=$2", event.Status, id); err != nil {
			return models.Order{}, err
		}
		if err = appendEvent(ctx, tx, id, event); err != nil {
			return models.Order{}, err
		}
		return readOrder(ctx, tx, id)
	})
}

func (s *Store) History(ctx context.Context, id int64) ([]models.StatusChange, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	rows, err := s.db.QueryContext(ctx, "SELECT status,changed_at FROM order_history WHERE order_id=$1 ORDER BY id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var changes []models.StatusChange
	for rows.Next() {
		var e models.StatusChange
		if err := rows.Scan(&e.Status, &e.ChangedAt); err != nil {
			return nil, err
		}
		e.ChangedAt = e.ChangedAt.UTC()
		changes = append(changes, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(changes) == 0 {
		return nil, models.ErrOrderNotFound
	}
	return changes, nil
}
