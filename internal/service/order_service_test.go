package service_test

import (
	"context"
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
)

func fresh() *service.OrderService { return service.NewOrderService(memory.NewOrderRepository()) }
func input() order.CreateOrderInput {
	return order.CreateOrderInput{Items: []order.Item{{Name: " Keyboard ", Quantity: 2, Price: 500}, {Name: "USB", Quantity: 3, Price: 10}}}
}
func TestCreate(t *testing.T) {
	ctx := context.Background()
	s := fresh()
	list, err := s.List(ctx)
	require.NoError(t, err)
	require.Equal(t, []order.Order{}, list)
	in := input()
	v, err := s.Create(ctx, in)
	require.NoError(t, err)
	require.EqualValues(t, 1030, v.TotalPrice)
	require.Equal(t, "Keyboard", v.Items[0].Name)
	require.Equal(t, order.StatusNew, v.Status)
	require.NotZero(t, v.CreatedAt)
	require.Equal(t, " Keyboard ", in.Items[0].Name)
	v.Items[0].Name = "changed"
	v.History[0].Status = "other"
	got, err := s.GetByID(ctx, v.ID)
	require.NoError(t, err)
	require.Equal(t, "Keyboard", got.Items[0].Name)
	h, err := s.History(ctx, v.ID)
	require.NoError(t, err)
	require.Equal(t, []order.StatusChange{{Status: "new", ChangedAt: v.CreatedAt}}, h)
	second, err := s.Create(ctx, input())
	require.NoError(t, err)
	list, err = s.List(ctx)
	require.NoError(t, err)
	require.Equal(t, []order.Order{got, second}, list)
	_, err = s.GetByID(ctx, 99)
	require.ErrorIs(t, err, order.ErrOrderNotFound)
	_, err = s.History(ctx, 0)
	require.ErrorIs(t, err, order.ErrInvalidOrder)
	_, err = s.GetByID(ctx, -1)
	require.ErrorIs(t, err, order.ErrInvalidOrder)
	_, err = s.UpdateStatus(ctx, 0, "cancelled")
	require.ErrorIs(t, err, order.ErrInvalidOrder)
}
func TestInvalid(t *testing.T) {
	for label, items := range map[string][]order.Item{
		"empty": nil, "space": {{Name: " \t", Quantity: 1, Price: 1}}, "zero": {{Name: "a", Price: 1}},
		"negative": {{Name: "a", Quantity: -1, Price: 1}}, "free": {{Name: "a", Quantity: 1}},
		"refund": {{Name: "a", Quantity: 1, Price: -1}}, "product": {{Name: "a", Quantity: 2, Price: math.MaxInt64}},
		"sum": {{Name: "a", Quantity: 1, Price: math.MaxInt64}, {Name: "b", Quantity: 1, Price: 1}},
	} {
		t.Run(label, func(t *testing.T) {
			_, err := fresh().Create(context.Background(), order.CreateOrderInput{Items: items})
			require.ErrorIs(t, err, order.ErrInvalidOrder)
		})
	}
}
func TestTransitions(t *testing.T) {
	ctx := context.Background()
	paths := map[order.Status][]order.Status{"new": {}, "processing": {"processing"}, "completed": {"processing", "completed"}, "cancelled": {"cancelled"}}
	for from, path := range paths {
		for _, to := range []order.Status{"new", "processing", "completed", "cancelled", "bad"} {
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
				want := map[string]bool{"new-processing": true, "new-cancelled": true, "processing-completed": true, "processing-cancelled": true}
				ok := want[string(from)+"-"+string(to)]
				switch {
				case ok:
					require.NoError(t, err)
					require.Equal(t, to, next.Status)
				case to == "bad":
					require.ErrorIs(t, err, order.ErrInvalidStatus)
				default:
					require.ErrorIs(t, err, order.ErrInvalidStatusTransition)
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
