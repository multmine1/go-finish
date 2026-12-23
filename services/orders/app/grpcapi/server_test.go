package grpcapi_test

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "example.com/order-service/gen/orders/v1"
	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/grpcserver"
	"example.com/order-service/services/orders/app/database/memory"
	"example.com/order-service/services/orders/app/grpcapi"
	"example.com/order-service/services/orders/app/service"
)

func TestRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	password := rand.Text()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	require.NoError(t, err)
	manager, err := auth.New("user", string(hash), rand.Text()+rand.Text(), time.Minute)
	require.NoError(t, err)
	token, err := manager.Login(auth.Credentials{Login: "user", Password: password})
	require.NoError(t, err)
	srv := grpcapi.New(service.NewOrderService(memory.NewOrderRepository()), manager, slog.Default())
	l := bufconn.Listen(1 << 20)
	defer l.Close()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	defer srv.Stop()
	conn, err := grpc.NewClient("passthrough:///memory",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return l.DialContext(ctx)
		}),
	)
	require.NoError(t, err)
	defer conn.Close()
	c := pb.NewOrderServiceClient(conn)
	_, err = c.ListOrders(ctx, &emptypb.Empty{})
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token.AccessToken)
	_, err = c.GetOrder(ctx, &pb.OrderID{})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = c.GetOrder(ctx, &pb.OrderID{Id: 10})
	require.Equal(t, codes.NotFound, status.Code(err))
	v, err := c.CreateOrder(ctx, &pb.CreateOrderRequest{Items: []*pb.Item{{Name: "Keyboard", Quantity: 2, Price: 500}}})
	require.NoError(t, err)
	require.EqualValues(t, 1000, v.TotalPrice)
	list, err := c.ListOrders(ctx, &emptypb.Empty{})
	require.NoError(t, err)
	require.Len(t, list.Orders, 1)
	id := &pb.OrderID{Id: v.Id}
	_, err = c.UpdateStatus(ctx, &pb.UpdateStatusRequest{Id: v.Id, Status: "completed"})
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	_, err = c.UpdateStatus(ctx, &pb.UpdateStatusRequest{Id: v.Id, Status: "processing"})
	require.NoError(t, err)
	got, err := c.GetOrder(ctx, id)
	require.NoError(t, err)
	require.Equal(t, "processing", got.Status)
	h, err := c.GetOrderHistory(ctx, id)
	require.NoError(t, err)
	require.Len(t, h.Changes, 2)
	require.Equal(t, "new", h.Changes[0].Status)
	require.NoError(t, grpcserver.Stop(ctx, srv))
	select {
	case err := <-done:
		require.True(t, err == nil || errors.Is(err, grpc.ErrServerStopped))
	case <-ctx.Done():
		t.Fatal("server stuck")
	}
}
