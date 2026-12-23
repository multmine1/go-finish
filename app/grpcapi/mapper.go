package grpcapi

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"example.com/order-service/app/models"
	pb "example.com/order-service/gen/orders/v1"
)

func toItems(items []models.Item) []*pb.Item {
	out := make([]*pb.Item, len(items))
	for i, v := range items {
		out[i] = &pb.Item{Name: v.Name, Quantity: int64(v.Quantity), Price: v.Price}
	}
	return out
}

func fromItems(items []*pb.Item) []models.Item {
	out := make([]models.Item, len(items))
	for i, v := range items {
		if v.GetQuantity() != int64(int(v.GetQuantity())) {
			continue
		}
		out[i] = models.Item{Name: v.GetName(), Quantity: int(v.GetQuantity()), Price: v.GetPrice()}
	}
	return out
}

func toOrder(v models.Order) *pb.Order {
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
	case errors.Is(err, models.ErrInvalidOrder), errors.Is(err, models.ErrInvalidStatus):
		return status.Error(codes.InvalidArgument, "invalid order or status")
	case errors.Is(err, models.ErrOrderNotFound):
		return status.Error(codes.NotFound, "order not found")
	case errors.Is(err, models.ErrInvalidStatusTransition):
		return status.Error(codes.FailedPrecondition, "invalid status transition")
	default:
		return status.Error(codes.Internal, "internal server error")
	}
}
