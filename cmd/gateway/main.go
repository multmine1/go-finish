package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	orders "example.com/order-service/gen/orders/v1"
	pb "example.com/order-service/gen/shop/v1"
	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/config"
	"example.com/order-service/internal/grpcapi"
	"example.com/order-service/internal/handler"
)

func main() {
	if err := run(); err != nil {
		slog.Error("gateway exited", "error", err)
		os.Exit(1)
	}
}
func dial(addr string) (*grpc.ClientConn, error) {
	return grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithUnaryInterceptor(func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", handler.Authorization(ctx))
		return invoke(ctx, method, req, reply, cc, opts...)
	}))
}
func run() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	c, err := config.Load()
	if err != nil {
		return err
	}
	tokens, err := auth.New(c.Login, c.Hash, c.Secret, c.TTL)
	if err != nil {
		return err
	}
	api, err := dial(os.Getenv("ORDERS_ADDR"))
	if err != nil {
		return err
	}
	defer api.Close()
	products, err := dial(os.Getenv("CATALOG_ADDR"))
	if err != nil {
		return err
	}
	defer products.Close()
	cart, err := dial(os.Getenv("CART_ADDR"))
	if err != nil {
		return err
	}
	defer cart.Close()
	extra := shopRoutes{pb.NewCatalogClient(products), pb.NewCartClient(cart)}
	r := handler.NewGatewayRouter(grpcapi.Client{Remote: orders.NewOrderServiceClient(api)}, slog.New(slog.NewJSONHandler(os.Stdout, nil)), tokens, extra.routes)
	srv := &http.Server{Addr: c.HTTP, Handler: r, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 12 * time.Second}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	select {
	case err = <-done:
		return err
	case <-ctx.Done():
	}
	shutdown, stop := context.WithTimeout(context.Background(), c.Shutdown)
	defer stop()
	err = srv.Shutdown(shutdown)
	if err != nil {
		_ = srv.Close()
	}
	if serveErr := <-done; !errors.Is(serveErr, http.ErrServerClosed) {
		return errors.Join(err, serveErr)
	}
	return err
}
