package service_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"example.com/order-service/internal/models"
	"example.com/order-service/services/orders/app/database/memory"
	"example.com/order-service/services/orders/app/service"
)

func fresh() *service.OrderService { return service.NewOrderService(memory.NewOrderRepository()) }

func input() models.CreateOrderInput {
	return models.CreateOrderInput{Items: []models.Item{{Name: " Keyboard ", Quantity: 2, Price: 500}, {Name: "USB", Quantity: 3, Price: 10}}}
}

func TestCreateAndReadOrder(t *testing.T) {
	ctx := context.Background()
	s := fresh()
	list, err := s.List(ctx)
	require.NoError(t, err)
	require.Equal(t, []models.Order{}, list)
	in := input()
	v, err := s.Create(ctx, in)
	require.NoError(t, err)
	require.EqualValues(t, 1030, v.TotalPrice)
	require.Equal(t, "Keyboard", v.Items[0].Name)
	require.Equal(t, models.StatusNew, v.Status)
	require.NotZero(t, v.CreatedAt)
	require.Equal(t, " Keyboard ", in.Items[0].Name)
	v.Items[0].Name = "changed"
	got, err := s.GetByID(ctx, v.ID)
	require.NoError(t, err)
	require.Equal(t, "Keyboard", got.Items[0].Name)
	h, err := s.History(ctx, v.ID)
	require.NoError(t, err)
	require.Equal(t, []models.StatusChange{{Status: "new", ChangedAt: v.CreatedAt}}, h)
	second, err := s.Create(ctx, input())
	require.NoError(t, err)
	list, err = s.List(ctx)
	require.NoError(t, err)
	require.Equal(t, []models.Order{got, second}, list)
	_, err = s.GetByID(ctx, 99)
	require.ErrorIs(t, err, models.ErrOrderNotFound)
	_, err = s.History(ctx, 0)
	require.ErrorIs(t, err, models.ErrInvalidOrder)
	_, err = s.GetByID(ctx, -1)
	require.ErrorIs(t, err, models.ErrInvalidOrder)
	_, err = s.UpdateStatus(ctx, 0, "cancelled")
	require.ErrorIs(t, err, models.ErrInvalidOrder)
}

func TestUpdateStatusTransitions(t *testing.T) {
	ctx := context.Background()
	paths := map[models.Status][]models.Status{
		"new":        {},
		"processing": {"processing"},
		"completed":  {"processing", "completed"},
		"cancelled":  {"cancelled"},
	}
	allowed := map[string]bool{
		"new-processing":       true,
		"new-cancelled":        true,
		"processing-completed": true,
		"processing-cancelled": true,
	}
	for from, path := range paths {
		for _, to := range []models.Status{"new", "processing", "completed", "cancelled", "bad"} {
			t.Run(string(from)+"-"+string(to), func(t *testing.T) {
				s := fresh()
				v, err := s.Create(ctx, input())
				require.NoError(t, err)
				for _, step := range path {
					_, err = s.UpdateStatus(ctx, v.ID, step)
					require.NoError(t, err)
				}
				before, err := s.History(ctx, v.ID)
				require.NoError(t, err)
				next, err := s.UpdateStatus(ctx, v.ID, to)
				ok := allowed[string(from)+"-"+string(to)]
				switch {
				case ok:
					require.NoError(t, err)
					require.Equal(t, to, next.Status)
				case to == "bad":
					require.ErrorIs(t, err, models.ErrInvalidStatus)
				default:
					require.ErrorIs(t, err, models.ErrInvalidStatusTransition)
				}
				h, err := s.History(ctx, v.ID)
				require.NoError(t, err)
				if ok {
					require.Len(t, h, len(before)+1)
					require.Equal(t, to, h[len(h)-1].Status)
					require.Equal(t, before, h[:len(before)])
				} else {
					require.Equal(t, before, h)
				}
				for i := 1; i < len(h); i++ {
					require.False(t, h[i].ChangedAt.Before(h[i-1].ChangedAt))
				}
			})
		}
	}
}

func TestOnlyCommittedOrderEmitsReceipt(t *testing.T) {
	var got []int64
	s := service.NewWithReceipts(memory.NewOrderRepository(), func(id int64) { got = append(got, id) })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := s.Create(ctx, input())
	require.ErrorIs(t, err, context.Canceled)
	require.Empty(t, got)
	v, err := s.Create(context.Background(), input())
	require.NoError(t, err)
	require.Equal(t, []int64{v.ID}, got)
}
