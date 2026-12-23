package grpcapi

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "example.com/order-service/gen/orders/v1"
	"example.com/order-service/internal/order"
)

type Client struct{ Remote pb.OrderServiceClient }

func domainErr(err error) error {
	switch status.Code(err) {
	case codes.InvalidArgument:
		return order.ErrInvalidOrder
	case codes.NotFound:
		return order.ErrOrderNotFound
	case codes.FailedPrecondition:
		return order.ErrInvalidStatusTransition
	case codes.Canceled:
		return context.Canceled
	case codes.DeadlineExceeded:
		return context.DeadlineExceeded
	default:
		return err
	}
}
func Decode(v *pb.Order, err error) (order.Order, error) {
	if err != nil {
		return order.Order{}, domainErr(err)
	}
	return order.Order{ID: v.Id, Items: fromItems(v.Items), Status: order.Status(v.Status), TotalPrice: v.TotalPrice, CreatedAt: v.CreatedAt.AsTime()}, nil
}
func (c Client) Create(ctx context.Context, in order.CreateOrderInput) (order.Order, error) {
	return Decode(c.Remote.CreateOrder(ctx, &pb.CreateOrderRequest{Items: toItems(in.Items)}))
}
func (c Client) GetByID(ctx context.Context, id int64) (order.Order, error) {
	return Decode(c.Remote.GetOrder(ctx, &pb.OrderID{Id: id}))
}
func (c Client) List(ctx context.Context) ([]order.Order, error) {
	r, err := c.Remote.ListOrders(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, domainErr(err)
	}
	out := make([]order.Order, len(r.Orders))
	for i, v := range r.Orders {
		out[i], _ = Decode(v, nil)
	}
	return out, nil
}
func (c Client) UpdateStatus(ctx context.Context, id int64, to order.Status) (order.Order, error) {
	return Decode(c.Remote.UpdateStatus(ctx, &pb.UpdateStatusRequest{Id: id, Status: string(to)}))
}
func (c Client) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	r, err := c.Remote.GetOrderHistory(ctx, &pb.OrderID{Id: id})
	if err != nil {
		return nil, domainErr(err)
	}
	out := make([]order.StatusChange, len(r.Changes))
	for i, v := range r.Changes {
		out[i] = order.StatusChange{Status: order.Status(v.Status), ChangedAt: v.ChangedAt.AsTime()}
	}
	return out, nil
}
