package receipt

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	pb "example.com/order-service/gen/receipt/v1"
	"example.com/order-service/services/orders/app/worker"
)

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
