package main

import (
	"log"

	"google.golang.org/grpc"

	pb "example.com/order-service/gen/shop/v1"
	"example.com/order-service/internal/grpcserver"
	"example.com/order-service/services/catalog/app"
)

func main() {
	server := grpc.NewServer()
	pb.RegisterCatalogServer(server, &app.Server{})
	if err := grpcserver.Run(server); err != nil {
		log.Fatal(err)
	}
}
