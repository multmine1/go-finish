package main

import (
	"fmt"
	"log"
	"os"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	orders "example.com/order-service/gen/orders/v1"
	pb "example.com/order-service/gen/shop/v1"
	"example.com/order-service/internal/grpcserver"
	"example.com/order-service/services/cart/app"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	catalogConn, err := grpc.NewClient(os.Getenv("CATALOG_ADDR"), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("connect to catalog: %w", err)
	}
	defer catalogConn.Close()
	ordersConn, err := grpc.NewClient(os.Getenv("ORDERS_ADDR"), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("connect to orders: %w", err)
	}
	defer ordersConn.Close()

	server := grpc.NewServer()
	cart := app.New(pb.NewCatalogClient(catalogConn), orders.NewOrderServiceClient(ordersConn))
	pb.RegisterCartServer(server, cart)
	return grpcserver.Run(server)
}
