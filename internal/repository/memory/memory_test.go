package memory_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
)

func TestNoAliasing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := memory.NewOrderRepository()
	s := service.NewOrderService(r)
	input := order.CreateOrderInput{Items: []order.Item{{Name: "A", Price: 100, Quantity: 1}}}
	got, err := s.Create(ctx, input)
	require.NoError(t, err)
	input.Items[0].Price = 300
	got.Items[0].Price = 700
	got.History[0].Status = "cancelled"
	_, err = s.UpdateStatus(ctx, got.ID, "completed")
	require.ErrorIs(t, err, order.ErrInvalidStatusTransition)
	_, err = s.UpdateStatus(ctx, got.ID, "processing")
	require.NoError(t, err)
	list, err := s.List(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 100, list[0].Items[0].Price)
	list[0].History[0].Status = "completed"
	h, err := s.History(ctx, got.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusNew, h[0].Status)
	require.Equal(t, order.StatusProcessing, h[1].Status)
	_, err = s.GetByID(ctx, 100)
	require.ErrorIs(t, err, order.ErrOrderNotFound)
	_, err = s.UpdateStatus(ctx, 100, "processing")
	require.ErrorIs(t, err, order.ErrOrderNotFound)
	cancel()
	_, err = s.List(ctx)
	require.ErrorIs(t, err, context.Canceled)
	_, err = s.Create(ctx, input)
	require.ErrorIs(t, err, context.Canceled)
	_, err = s.GetByID(ctx, got.ID)
	require.ErrorIs(t, err, context.Canceled)
}
