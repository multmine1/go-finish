package models

import (
	"math"
	"strings"
	"time"
)

func NewOrder(items []Item) (Order, error) {
	if len(items) == 0 {
		return Order{}, ErrInvalidOrder
	}
	result := Order{
		Items:     make([]Item, len(items)),
		Status:    StatusNew,
		CreatedAt: time.Now().UTC().Truncate(time.Microsecond),
	}
	for i, item := range items {
		item.Name = strings.TrimSpace(item.Name)
		if item.Name == "" || strings.ContainsRune(item.Name, 0) || item.Price <= 0 || item.Quantity <= 0 {
			return Order{}, ErrInvalidOrder
		}
		if item.Price > (math.MaxInt64-result.TotalPrice)/int64(item.Quantity) {
			return Order{}, ErrInvalidOrder
		}
		result.TotalPrice += item.Price * int64(item.Quantity)
		result.Items[i] = item
	}
	return result, nil
}

func (s Status) Valid() bool {
	switch s {
	case StatusNew, StatusProcessing, StatusCompleted, StatusCancelled:
		return true
	default:
		return false
	}
}

func (s Status) CanChangeTo(next Status) bool {
	switch s {
	case StatusNew:
		return next == StatusProcessing || next == StatusCancelled
	case StatusProcessing:
		return next == StatusCompleted || next == StatusCancelled
	default:
		return false
	}
}
