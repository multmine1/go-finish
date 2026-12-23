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
	"example.com/order-service/internal/routers"
	orderclient "example.com/order-service/services/gateway/app/orders"
	shop "example.com/order-service/services/gateway/app/routers"
)

func main() {
	if err := run(); err != nil {
		slog.Error("gateway exited", "error", err)
		os.Exit(1)
	}
}

func dial(addr string, timeout time.Duration) (*grpc.ClientConn, error) {
	return grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(forwardAuthorization(timeout)),
	)
}

func forwardAuthorization(timeout time.Duration) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any,
		cc *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", routers.Authorization(ctx))
		return invoke(ctx, method, req, reply, cc, opts...)
	}
}

func run() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	c, err := config.LoadHTTP()
	if err != nil {
		return err
	}
	tokens, err := auth.New(c.Login, c.Hash, c.Secret, c.TTL)
	if err != nil {
		return err
	}
	timeout, err := config.Duration("GATEWAY_RPC_TIMEOUT")
	if err != nil {
		return err
	}
	api, err := dial(os.Getenv("ORDERS_ADDR"), timeout)
	if err != nil {
		return err
	}
	defer api.Close()
	products, err := dial(os.Getenv("CATALOG_ADDR"), timeout)
	if err != nil {
		return err
	}
	defer products.Close()
	cart, err := dial(os.Getenv("CART_ADDR"), timeout)
	if err != nil {
		return err
	}
	defer cart.Close()
	extra := shop.Shop{Catalog: pb.NewCatalogClient(products), Cart: pb.NewCartClient(cart)}
	client := orderclient.Client{Remote: orders.NewOrderServiceClient(api)}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	r := routers.NewGatewayRouter(client, log, tokens, extra.Register)
	srv := &http.Server{
		Addr:              c.HTTP,
		Handler:           r,
		ReadHeaderTimeout: c.ReadHeader,
		ReadTimeout:       c.Read,
		WriteTimeout:      c.Write,
		IdleTimeout:       c.Idle,
	}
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
		err = errors.Join(err, srv.Close())
	}
	if serveErr := <-done; !errors.Is(serveErr, http.ErrServerClosed) {
		return errors.Join(err, serveErr)
	}
	return err
}
