package main

import (
	"context"
	"errors"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	orders "example.com/order-service/gen/orders/v1"
	pb "example.com/order-service/gen/shop/v1"
	"example.com/order-service/internal/grpcapi"
	"example.com/order-service/internal/shop"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	s := grpc.NewServer()
	switch os.Getenv("SHOP_SERVICE") {
	case "catalog":
		pb.RegisterCatalogServer(s, &shop.Catalog{})
	case "cart":
		catalog, err := grpc.NewClient(os.Getenv("CATALOG_ADDR"), grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			return err
		}
		defer catalog.Close()
		api, err := grpc.NewClient(os.Getenv("ORDERS_ADDR"), grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			return err
		}
		defer api.Close()
		pb.RegisterCartServer(s, shop.NewCart(pb.NewCatalogClient(catalog), orders.NewOrderServiceClient(api)))
	default:
		return errors.New("SHOP_SERVICE must be catalog or cart")
	}
	l, err := net.Listen("tcp", ":9090")
	if err != nil {
		return err
	}
	return grpcapi.ServeUntil(ctx, s, l, 6*time.Second)
}
