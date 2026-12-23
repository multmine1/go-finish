package memory

import (
	"context"
	"slices"
	"sync"

	"example.com/order-service/internal/order"
)

type OrderRepository struct {
	mu    sync.RWMutex
	items []order.Order
}

func NewOrderRepository() *OrderRepository { return &OrderRepository{} }

func clone(v order.Order) order.Order {
	v.Items = slices.Clone(v.Items)
	v.History = slices.Clone(v.History)
	return v
}
func (r *OrderRepository) Create(ctx context.Context, v order.Order) (order.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return order.Order{}, err
	}
	v.ID = int64(len(r.items)) + 1
	r.items = append(r.items, clone(v))
	return v, nil
}
func (r *OrderRepository) find(ctx context.Context, id int64) (*order.Order, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if id < 1 || id > int64(len(r.items)) {
		return nil, order.ErrOrderNotFound
	}
	return &r.items[id-1], nil
}
func (r *OrderRepository) GetByID(ctx context.Context, id int64) (order.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v, err := r.find(ctx, id)
	if err != nil {
		return order.Order{}, err
	}
	return clone(*v), nil
}
func (r *OrderRepository) List(ctx context.Context) ([]order.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := make([]order.Order, len(r.items))
	for i, v := range r.items {
		out[i] = clone(v)
	}
	return out, nil
}
func (r *OrderRepository) Update(ctx context.Context, id int64, change order.Change) (order.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, err := r.find(ctx, id)
	if err != nil {
		return order.Order{}, err
	}
	event, err := change(v.Status)
	if err != nil {
		return order.Order{}, err
	}
	v.Status = event.Status
	v.History = append(v.History, event)
	return clone(*v), nil
}
func (r *OrderRepository) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	v, err := r.GetByID(ctx, id)
	return v.History, err
}
