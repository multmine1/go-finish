package app

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "example.com/order-service/gen/receipt/v1"
)

type Prepare func(ctx context.Context, workerID int, orderID int64)

type server struct {
	pb.UnimplementedReceiptServiceServer
	prepare Prepare
}

func NewServer(job Prepare) *grpc.Server {
	srv := grpc.NewServer(grpc.MaxRecvMsgSize(1024))
	pb.RegisterReceiptServiceServer(srv, &server{prepare: job})
	return srv
}

func (s *server) ProcessOrder(ctx context.Context, in *pb.ProcessOrderRequest) (*emptypb.Empty, error) {
	if in.GetOrderId() <= 0 || in.GetWorkerId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "positive IDs required")
	}
	s.prepare(ctx, int(in.WorkerId), in.OrderId)
	if err := ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	return &emptypb.Empty{}, nil
}
