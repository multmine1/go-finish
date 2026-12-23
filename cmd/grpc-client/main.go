package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "example.com/order-service/gen/orders/v1"
)

func main() {
	addr := flag.String("addr", os.Getenv("GRPC_ENDPOINT"), "gRPC endpoint")
	id := flag.Int64("id", 1, "order ID")
	demo := flag.Bool("demo", false, "create an order and set processing")
	flag.Parse()
	if *addr == "" {
		log.Fatal("set GRPC_ENDPOINT or use -addr")
	}
	if err := run(*addr, *id, *demo); err != nil {
		log.Fatal(err)
	}
}

func run(addr string, id int64, demo bool) error {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+os.Getenv("TOKEN"))
	c := pb.NewOrderServiceClient(conn)
	if demo {
		v, err := c.CreateOrder(ctx, &pb.CreateOrderRequest{Items: []*pb.Item{{Name: "Keyboard", Quantity: 2, Price: 500}}})
		if err != nil {
			return err
		}
		id = v.Id
		list, err := c.ListOrders(ctx, &emptypb.Empty{})
		if err != nil {
			return err
		}
		fmt.Println("orders:", len(list.Orders))
		if _, err = c.UpdateStatus(ctx, &pb.UpdateStatusRequest{Id: id, Status: "processing"}); err != nil {
			return err
		}
	}
	req := &pb.OrderID{Id: id}
	v, err := c.GetOrder(ctx, req)
	if err != nil {
		return err
	}
	h, err := c.GetOrderHistory(ctx, req)
	if err != nil {
		return err
	}
	fmt.Println(protojson.Format(v))
	fmt.Println(protojson.Format(h))
	return nil
}
