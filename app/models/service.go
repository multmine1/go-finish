package models

import "context"

type Service interface {
	Create(context.Context, CreateOrderInput) (Order, error)
	GetByID(context.Context, int64) (Order, error)
	List(context.Context) ([]Order, error)
	UpdateStatus(context.Context, int64, Status) (Order, error)
	History(context.Context, int64) ([]StatusChange, error)
}
