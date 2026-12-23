package models

import "context"

type Change func(current Status) (StatusChange, error)

type Repository interface {
	Create(context.Context, Order) (Order, error)
	GetByID(context.Context, int64) (Order, error)
	List(context.Context) ([]Order, error)
	Update(context.Context, int64, Change) (Order, error)
	History(context.Context, int64) ([]StatusChange, error)
}
