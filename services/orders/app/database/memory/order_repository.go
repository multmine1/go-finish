package memory

import (
	"context"
	"slices"
	"sync"

	"example.com/order-service/internal/models"
)

type record struct {
	order   models.Order
	history []models.StatusChange
}

type OrderRepository struct {
	mu     sync.RWMutex
	orders []record
}

func NewOrderRepository() *OrderRepository { return &OrderRepository{} }

func clone(v models.Order) models.Order {
	v.Items = slices.Clone(v.Items)
	return v
}

func (r *OrderRepository) Create(ctx context.Context, v models.Order) (models.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return models.Order{}, err
	}
	v.ID = int64(len(r.orders)) + 1
	r.orders = append(r.orders, record{
		order:   clone(v),
		history: []models.StatusChange{{Status: v.Status, ChangedAt: v.CreatedAt}},
	})
	return v, nil
}

func (r *OrderRepository) find(ctx context.Context, id int64) (*record, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if id < 1 || id > int64(len(r.orders)) {
		return nil, models.ErrOrderNotFound
	}
	return &r.orders[id-1], nil
}

func (r *OrderRepository) GetByID(ctx context.Context, id int64) (models.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v, err := r.find(ctx, id)
	if err != nil {
		return models.Order{}, err
	}
	return clone(v.order), nil
}

func (r *OrderRepository) List(ctx context.Context) ([]models.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := make([]models.Order, len(r.orders))
	for i, v := range r.orders {
		out[i] = clone(v.order)
	}
	return out, nil
}

func (r *OrderRepository) Update(ctx context.Context, id int64, change models.Change) (models.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, err := r.find(ctx, id)
	if err != nil {
		return models.Order{}, err
	}
	event, err := change(v.order.Status)
	if err != nil {
		return models.Order{}, err
	}
	v.order.Status = event.Status
	v.history = append(v.history, event)
	return clone(v.order), nil
}

func (r *OrderRepository) History(ctx context.Context, id int64) ([]models.StatusChange, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v, err := r.find(ctx, id)
	if err != nil {
		return nil, err
	}
	return slices.Clone(v.history), nil
}
