package shop

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	orders "example.com/order-service/gen/orders/v1"
	pb "example.com/order-service/gen/shop/v1"
)

type catalogStub struct{ pb.CatalogClient }

func (catalogStub) Products(ctx context.Context, v *emptypb.Empty, _ ...grpc.CallOption) (*pb.ProductList, error) {
	return new(Catalog).Products(ctx, v)
}

type orderStub struct {
	orders.OrderServiceClient
	started chan struct{}
	release chan struct{}
}

func (s orderStub) CreateOrder(ctx context.Context, v *orders.CreateOrderRequest, _ ...grpc.CallOption) (*orders.Order, error) {
	close(s.started)
	select {
	case <-s.release:
		return &orders.Order{Items: v.Items}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func TestCheckout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client := orderStub{started: make(chan struct{}), release: make(chan struct{})}
	cart := NewCart(catalogStub{}, client)
	_, err := cart.Put(ctx, &pb.Line{Sku: "no", Quantity: 2})
	require.Equal(t, codes.NotFound, status.Code(err))
	line := &pb.Line{Sku: "keyboard", Quantity: 2}
	_, err = cart.Put(ctx, line)
	require.NoError(t, err)
	_, err = cart.Checkout(ctx, nil)
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	ctx = metadata.NewIncomingContext(ctx, metadata.Pairs("authorization", "Bearer test"))
	done := make(chan struct{})
	go func() {
		defer close(done)
		v, err := cart.Checkout(ctx, nil)
		if err != nil || len(v.Items) != 1 || v.Items[0].Price != 500 {
			t.Error("wrong checkout", err)
		}
	}()
	select {
	case <-client.started:
	case <-ctx.Done():
		t.Fatal("no checkout")
	}
	_, err = cart.Checkout(ctx, nil)
	require.Equal(t, codes.Aborted, status.Code(err))
	_, err = cart.Put(ctx, line)
	require.Equal(t, codes.Aborted, status.Code(err))
	close(client.release)
	<-done
	b, err := cart.Get(ctx, nil)
	require.NoError(t, err)
	require.Empty(t, b.Lines)
}
