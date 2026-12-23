package catalog

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"

	pb "example.com/order-service/gen/shop/v1"
)

type Server struct{ pb.UnimplementedCatalogServer }

func (*Server) Products(context.Context, *emptypb.Empty) (*pb.ProductList, error) {
	return &pb.ProductList{Products: []*pb.Product{
		{Sku: "keyboard", Name: "Keyboard", Price: 500},
		{Sku: "mouse", Name: "Mouse", Price: 250},
	}}, nil
}
