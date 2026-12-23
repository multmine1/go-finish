package grpcapi

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "example.com/order-service/gen/orders/v1"
	"example.com/order-service/internal/order"
)

func toItems(items []order.Item) []*pb.Item {
	out := make([]*pb.Item, len(items))
	for i, v := range items {
		out[i] = &pb.Item{Name: v.Name, Quantity: int64(v.Quantity), Price: v.Price}
	}
	return out
}
func fromItems(items []*pb.Item) []order.Item {
	out := make([]order.Item, len(items))
	for i, v := range items {
		if v.GetQuantity() != int64(int(v.GetQuantity())) {
			continue
		}
		out[i] = order.Item{Name: v.GetName(), Quantity: int(v.GetQuantity()), Price: v.GetPrice()}
	}
	return out
}
func toOrder(v order.Order) *pb.Order {
	return &pb.Order{Id: v.ID, Items: toItems(v.Items), TotalPrice: v.TotalPrice, Status: string(v.Status), CreatedAt: timestamppb.New(v.CreatedAt)}
}
func rpcError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request cancelled")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "operation timed out")
	case errors.Is(err, order.ErrInvalidOrder), errors.Is(err, order.ErrInvalidStatus):
		return status.Error(codes.InvalidArgument, "invalid order or status")
	case errors.Is(err, order.ErrOrderNotFound):
		return status.Error(codes.NotFound, "order not found")
	case errors.Is(err, order.ErrInvalidStatusTransition):
		return status.Error(codes.FailedPrecondition, "invalid status transition")
	default:
		return status.Error(codes.Internal, "internal server error")
	}
}
