package receipt

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "example.com/order-service/gen/receipt/v1"
	"example.com/order-service/internal/worker"
)

type server struct {
	pb.UnimplementedReceiptServiceServer
	prepare worker.Job
}

func Server(job worker.Job) *grpc.Server {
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

func Connect(addr string, timeout time.Duration, log *slog.Logger) (worker.Job, func() error, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, err
	}
	client := pb.NewReceiptServiceClient(conn)
	job := func(ctx context.Context, workerID int, orderID int64) {
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		_, err := client.ProcessOrder(ctx, &pb.ProcessOrderRequest{OrderId: orderID, WorkerId: int32(workerID)})
		l := log.With("order_id", orderID, "worker_id", workerID, "rpc_code", status.Code(err).String())
		switch status.Code(err) {
		case codes.OK:
			l.Info("remote receipt ready")
		case codes.Unavailable:
			l.Warn("receipt service unavailable")
		case codes.DeadlineExceeded, codes.Canceled:
			l.Warn("remote receipt cancelled")
		default:
			l.Error("remote receipt failed")
		}
	}
	return job, conn.Close, nil
}
