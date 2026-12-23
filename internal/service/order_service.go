package service

import (
	"context"
	"math"
	"strings"
	"time"

	"example.com/order-service/internal/order"
)

type OrderService struct {
	repository order.Repository
	notify     func(int64)
}

func NewWithReceipts(r order.Repository, notify func(int64)) *OrderService {
	return &OrderService{repository: r, notify: notify}
}

func NewOrderService(r order.Repository) *OrderService { return &OrderService{repository: r} }

func (s *OrderService) Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error) {
	if len(input.Items) == 0 {
		return order.Order{}, order.ErrInvalidOrder
	}
	v := order.Order{Items: make([]order.Item, len(input.Items)), Status: order.StatusNew, CreatedAt: time.Now().UTC().Truncate(time.Microsecond)}
	for i, item := range input.Items {
		item.Name = strings.TrimSpace(item.Name)
		if item.Name == "" || strings.ContainsRune(item.Name, 0) || item.Price <= 0 || item.Quantity <= 0 {
			return order.Order{}, order.ErrInvalidOrder
		}
		if item.Price > (math.MaxInt64-v.TotalPrice)/int64(item.Quantity) {
			return order.Order{}, order.ErrInvalidOrder
		}
		v.TotalPrice += item.Price * int64(item.Quantity)
		v.Items[i] = item
	}
	v.History = []order.StatusChange{{Status: v.Status, ChangedAt: v.CreatedAt}}
	saved, err := s.repository.Create(ctx, v)
	if err == nil && s.notify != nil {
		s.notify(saved.ID)
	}
	return saved, err
}
func (s *OrderService) GetByID(ctx context.Context, id int64) (order.Order, error) {
	if id <= 0 {
		return order.Order{}, order.ErrInvalidOrder
	}
	return s.repository.GetByID(ctx, id)
}
func (s *OrderService) List(ctx context.Context) ([]order.Order, error) {
	return s.repository.List(ctx)
}
func (s *OrderService) UpdateStatus(ctx context.Context, id int64, to order.Status) (order.Order, error) {
	if id <= 0 {
		return order.Order{}, order.ErrInvalidOrder
	}
	switch to {
	case order.StatusNew, order.StatusProcessing, order.StatusCompleted, order.StatusCancelled:
	default:
		return order.Order{}, order.ErrInvalidStatus
	}
	return s.repository.Update(ctx, id, func(from order.Status) (order.StatusChange, error) {
		allowed := from == order.StatusNew && (to == order.StatusProcessing || to == order.StatusCancelled) ||
			from == order.StatusProcessing && (to == order.StatusCompleted || to == order.StatusCancelled)
		if !allowed {
			return order.StatusChange{}, order.ErrInvalidStatusTransition
		}
		return order.StatusChange{Status: to, ChangedAt: time.Now().UTC().Truncate(time.Microsecond)}, nil
	})
}
func (s *OrderService) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	if id <= 0 {
		return nil, order.ErrInvalidOrder
	}
	return s.repository.History(ctx, id)
}
