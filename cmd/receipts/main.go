package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"example.com/order-service/internal/config"
	"example.com/order-service/internal/grpcapi"
	"example.com/order-service/internal/receipt"
	"example.com/order-service/internal/worker"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("receipt service stopped", "error", err)
		os.Exit(1)
	}
}
func run(log *slog.Logger) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	c, err := config.Load()
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp", c.GRPC)
	if err != nil {
		return err
	}
	defer l.Close()
	log.Info("receipt service listening", "address", l.Addr().String())
	return grpcapi.ServeUntil(ctx, receipt.Server(worker.Receipt(log, c.Delay)), l, c.Shutdown)
}
