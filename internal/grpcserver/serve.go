package grpcserver

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"

	"example.com/order-service/internal/config"
)

func Run(server *grpc.Server) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	timeout, err := config.Duration("SHUTDOWN_TIMEOUT")
	if err != nil {
		return err
	}
	addr := os.Getenv("GRPC_ADDR")
	if addr == "" {
		return errors.New("GRPC_ADDR is required")
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer l.Close()
	slog.Info("gRPC listening", "address", l.Addr().String())
	return ServeUntil(ctx, server, l, timeout)
}

func ServeUntil(ctx context.Context, server *grpc.Server, l net.Listener, budget time.Duration) error {
	done := make(chan error, 1)
	go func() { done <- server.Serve(l) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	drain, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	err := Stop(drain, server)
	serveErr := <-done
	if errors.Is(serveErr, grpc.ErrServerStopped) {
		serveErr = nil
	}
	return errors.Join(err, serveErr)
}

func Stop(ctx context.Context, srv *grpc.Server) error {
	done := make(chan struct{})
	go func() { srv.GracefulStop(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		srv.Stop()
		<-done
		return ctx.Err()
	}
}
