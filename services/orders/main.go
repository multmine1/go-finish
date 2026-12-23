package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/config"
	"example.com/order-service/internal/grpcserver"
	"example.com/order-service/internal/receipt"
	"example.com/order-service/internal/routers"
	"example.com/order-service/services/orders/app/database/postgres"
	"example.com/order-service/services/orders/app/grpcapi"
	receiptclient "example.com/order-service/services/orders/app/receipt"
	"example.com/order-service/services/orders/app/service"
	"example.com/order-service/services/orders/app/worker"
)

// @title Orders
// @version 2.0
// @BasePath /
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Вставьте Bearer, пробел и access_token из POST /api/v1/auth/login.
func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c, err := config.LoadOrders()
	if err != nil {
		return err
	}
	tokens, err := auth.New(c.Login, c.Hash, c.Secret, c.TTL)
	if err != nil {
		return err
	}
	db, err := postgres.Open(ctx, c.DSN)
	if err != nil {
		return errors.New("check DATABASE_URL and PostgreSQL availability")
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Error("close database", "error", err)
			return
		}
		log.Info("database closed")
	}()
	listener, err := net.Listen("tcp", c.HTTP)
	if err != nil {
		return err
	}
	defer listener.Close()
	rpcListener, err := net.Listen("tcp", c.GRPC)
	if err != nil {
		return err
	}
	defer rpcListener.Close()
	job := receipt.Local(log, c.Delay)
	if c.ReceiptAddr != "" {
		remote, closeRPC, err := receiptclient.Connect(c.ReceiptAddr, c.ReceiptTimeout, log)
		if err != nil {
			return err
		}
		defer closeRPC()
		job = remote
	}
	pool := worker.New(context.Background(), c.Workers, c.Queue, log, job)
	svc := service.NewWithReceipts(postgres.New(db, c.DBTimeout), pool.Submit)
	api := routers.NewRouter(svc, log, tokens)
	srv := &http.Server{
		Handler:           api,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	rpc := grpcapi.New(svc, tokens, log)
	httpDone, rpcDone := make(chan error, 1), make(chan error, 1)
	go func() { httpDone <- srv.Serve(listener); close(httpDone) }()
	go func() { rpcDone <- rpc.Serve(rpcListener); close(rpcDone) }()
	log.Info("listening", "http", listener.Addr().String(), "grpc", rpcListener.Addr().String(), "workers", c.Workers)
	var cause error
	select {
	case <-ctx.Done():
	case cause = <-httpDone:
	case cause = <-rpcDone:
	}
	log.Info("shutdown started")
	shutdown, cancel := context.WithTimeout(context.Background(), c.Shutdown)
	defer cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- grpcserver.Stop(shutdown, rpc) }()
	httpErr := srv.Shutdown(shutdown)
	if httpErr != nil {
		httpErr = errors.Join(httpErr, srv.Close())
	}
	rpcErr := <-stopped
	serveErr := <-httpDone
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	rpcServeErr := <-rpcDone
	log.Info("transports stopped", "http_error", httpErr, "grpc_error", rpcErr)
	poolErr := pool.Stop(shutdown)
	log.Info("workers stopped", "error", poolErr)
	return errors.Join(cause, serveErr, rpcServeErr, httpErr, rpcErr, poolErr)
}
