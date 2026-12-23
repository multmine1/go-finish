package service

import (
	"context"
	"fmt"
	"time"

	"example.com/order-service/internal/models"
)

type OrderService struct {
	repository models.Repository
	notify     func(int64)
}

func NewWithReceipts(r models.Repository, notify func(int64)) *OrderService {
	return &OrderService{repository: r, notify: notify}
}

func NewOrderService(r models.Repository) *OrderService { return &OrderService{repository: r} }

func (s *OrderService) Create(ctx context.Context, input models.CreateOrderInput) (models.Order, error) {
	draft, err := models.NewOrder(input.Items)
	if err != nil {
		return models.Order{}, err
	}
	saved, err := s.repository.Create(ctx, draft)
	if err != nil {
		return models.Order{}, fmt.Errorf("create order: %w", err)
	}
	if s.notify != nil {
		s.notify(saved.ID)
	}
	return saved, nil
}

func (s *OrderService) GetByID(ctx context.Context, id int64) (models.Order, error) {
	if id <= 0 {
		return models.Order{}, models.ErrInvalidOrder
	}
	return s.repository.GetByID(ctx, id)
}

func (s *OrderService) List(ctx context.Context) ([]models.Order, error) {
	return s.repository.List(ctx)
}

func (s *OrderService) UpdateStatus(ctx context.Context, id int64, to models.Status) (models.Order, error) {
	if id <= 0 {
		return models.Order{}, models.ErrInvalidOrder
	}
	if !to.Valid() {
		return models.Order{}, models.ErrInvalidStatus
	}
	return s.repository.Update(ctx, id, func(from models.Status) (models.StatusChange, error) {
		if !from.CanChangeTo(to) {
			return models.StatusChange{}, models.ErrInvalidStatusTransition
		}
		return models.StatusChange{Status: to, ChangedAt: time.Now().UTC().Truncate(time.Microsecond)}, nil
	})
}

func (s *OrderService) History(ctx context.Context, id int64) ([]models.StatusChange, error) {
	if id <= 0 {
		return nil, models.ErrInvalidOrder
	}
	return s.repository.History(ctx, id)
}
