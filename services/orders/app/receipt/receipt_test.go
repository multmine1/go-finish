package receipt_test

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"example.com/order-service/internal/grpcserver"
	"example.com/order-service/services/orders/app/receipt"
	receipts "example.com/order-service/services/receipts/app"
)

func TestReceiptRPC(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer l.Close()
	got := make(chan [2]int64, 2)
	cancelled := make(chan struct{})
	server := receipts.NewServer(func(ctx context.Context, w int, id int64) {
		got <- [2]int64{int64(w), id}
		if id == 2 {
			<-ctx.Done()
			close(cancelled)
		}
	})
	serverCtx, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- grpcserver.ServeUntil(serverCtx, server, l, time.Second) }()
	var buf bytes.Buffer
	job, closeConn, err := receipt.Connect(l.Addr().String(), 450*time.Millisecond, slog.New(slog.NewJSONHandler(&buf, nil)))
	require.NoError(t, err)
	defer closeConn()
	job(ctx, 3, 1)
	require.Contains(t, buf.String(), "remote receipt ready")
	require.Equal(t, [2]int64{3, 1}, <-got)
	job(ctx, 3, -1)
	require.Contains(t, buf.String(), "InvalidArgument")
	job(ctx, 4, 2)
	require.Contains(t, buf.String(), "DeadlineExceeded")
	select {
	case <-cancelled:
	case <-ctx.Done():
		t.Fatal("deadline did not reach the server")
	}
	stop()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal("RPC server did not stop")
	}
	job(ctx, 1, 3)
	require.Contains(t, buf.String(), "receipt service unavailable")
	require.Contains(t, buf.String(), "Unavailable")
}
