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

	"example.com/order-service/app/cart"
	"example.com/order-service/app/catalog"
	"example.com/order-service/app/grpcapi"
	orders "example.com/order-service/gen/orders/v1"
	pb "example.com/order-service/gen/shop/v1"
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
		pb.RegisterCatalogServer(s, &catalog.Server{})
	case "cart":
		catalogConn, err := grpc.NewClient(os.Getenv("CATALOG_ADDR"), grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			return err
		}
		defer catalogConn.Close()
		api, err := grpc.NewClient(os.Getenv("ORDERS_ADDR"), grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			return err
		}
		defer api.Close()
		pb.RegisterCartServer(s, cart.New(pb.NewCatalogClient(catalogConn), orders.NewOrderServiceClient(api)))
	default:
		return errors.New("SHOP_SERVICE must be catalog or cart")
	}
	l, err := net.Listen("tcp", ":9090")
	if err != nil {
		return err
	}
	return grpcapi.ServeUntil(ctx, s, l, 6*time.Second)
}
