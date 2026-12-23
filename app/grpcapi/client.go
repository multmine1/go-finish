package grpcapi

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"example.com/order-service/app/models"
	pb "example.com/order-service/gen/orders/v1"
)

type Client struct{ Remote pb.OrderServiceClient }

func domainErr(err error) error {
	switch status.Code(err) {
	case codes.InvalidArgument:
		return models.ErrInvalidOrder
	case codes.NotFound:
		return models.ErrOrderNotFound
	case codes.FailedPrecondition:
		return models.ErrInvalidStatusTransition
	case codes.Canceled:
		return context.Canceled
	case codes.DeadlineExceeded:
		return context.DeadlineExceeded
	default:
		return err
	}
}

func Decode(v *pb.Order, err error) (models.Order, error) {
	if err != nil {
		return models.Order{}, domainErr(err)
	}
	if v == nil || !v.CreatedAt.IsValid() {
		return models.Order{}, errors.New("invalid order response")
	}
	return models.Order{
		ID:         v.Id,
		Items:      fromItems(v.Items),
		Status:     models.Status(v.Status),
		TotalPrice: v.TotalPrice,
		CreatedAt:  v.CreatedAt.AsTime(),
	}, nil
}

func (c Client) Create(ctx context.Context, in models.CreateOrderInput) (models.Order, error) {
	return Decode(c.Remote.CreateOrder(ctx, &pb.CreateOrderRequest{Items: toItems(in.Items)}))
}

func (c Client) GetByID(ctx context.Context, id int64) (models.Order, error) {
	return Decode(c.Remote.GetOrder(ctx, &pb.OrderID{Id: id}))
}

func (c Client) List(ctx context.Context) ([]models.Order, error) {
	r, err := c.Remote.ListOrders(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, domainErr(err)
	}
	out := make([]models.Order, len(r.Orders))
	for i, v := range r.Orders {
		out[i], err = Decode(v, nil)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (c Client) UpdateStatus(ctx context.Context, id int64, to models.Status) (models.Order, error) {
	return Decode(c.Remote.UpdateStatus(ctx, &pb.UpdateStatusRequest{Id: id, Status: string(to)}))
}

func (c Client) History(ctx context.Context, id int64) ([]models.StatusChange, error) {
	r, err := c.Remote.GetOrderHistory(ctx, &pb.OrderID{Id: id})
	if err != nil {
		return nil, domainErr(err)
	}
	out := make([]models.StatusChange, len(r.Changes))
	for i, v := range r.Changes {
		out[i] = models.StatusChange{Status: models.Status(v.Status), ChangedAt: v.ChangedAt.AsTime()}
	}
	return out, nil
}
