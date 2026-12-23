package models_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"example.com/order-service/internal/models"
)

func TestNewRejectsInvalidItems(t *testing.T) {
	for label, items := range map[string][]models.Item{
		"no items":          nil,
		"zero byte in name": {{Name: "a\x00b", Quantity: 1, Price: 1}},
		"blank name":        {{Name: " \t", Quantity: 1, Price: 1}},
		"zero quantity":     {{Name: "a", Price: 1}},
		"negative quantity": {{Name: "a", Quantity: -1, Price: 1}},
		"zero price":        {{Name: "a", Quantity: 1}},
		"negative price":    {{Name: "a", Quantity: 1, Price: -1}},
		"item overflow":     {{Name: "a", Quantity: 2, Price: math.MaxInt64}},
		"total overflow":    {{Name: "a", Quantity: 1, Price: math.MaxInt64}, {Name: "b", Quantity: 1, Price: 1}},
	} {
		t.Run(label, func(t *testing.T) {
			_, err := models.NewOrder(items)
			require.ErrorIs(t, err, models.ErrInvalidOrder)
		})
	}
}

func TestNewAcceptsMaxTotal(t *testing.T) {
	got, err := models.NewOrder([]models.Item{{Name: "item", Quantity: 1, Price: math.MaxInt64}})
	require.NoError(t, err)
	require.EqualValues(t, math.MaxInt64, got.TotalPrice)
}
