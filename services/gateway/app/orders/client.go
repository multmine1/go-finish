package orders

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"

	pb "example.com/order-service/gen/orders/v1"
	"example.com/order-service/internal/models"
	"example.com/order-service/internal/orderpb"
)

type Client struct{ Remote pb.OrderServiceClient }

func (c Client) Create(ctx context.Context, in models.CreateOrderInput) (models.Order, error) {
	return orderpb.Decode(c.Remote.CreateOrder(ctx, &pb.CreateOrderRequest{Items: orderpb.ToItems(in.Items)}))
}

func (c Client) GetByID(ctx context.Context, id int64) (models.Order, error) {
	return orderpb.Decode(c.Remote.GetOrder(ctx, &pb.OrderID{Id: id}))
}

func (c Client) List(ctx context.Context) ([]models.Order, error) {
	r, err := c.Remote.ListOrders(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, orderpb.DomainError(err)
	}
	out := make([]models.Order, len(r.Orders))
	for i, v := range r.Orders {
		out[i], err = orderpb.Decode(v, nil)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (c Client) UpdateStatus(ctx context.Context, id int64, to models.Status) (models.Order, error) {
	return orderpb.Decode(c.Remote.UpdateStatus(ctx, &pb.UpdateStatusRequest{Id: id, Status: string(to)}))
}

func (c Client) History(ctx context.Context, id int64) ([]models.StatusChange, error) {
	r, err := c.Remote.GetOrderHistory(ctx, &pb.OrderID{Id: id})
	if err != nil {
		return nil, orderpb.DomainError(err)
	}
	out := make([]models.StatusChange, len(r.Changes))
	for i, v := range r.Changes {
		out[i] = models.StatusChange{Status: models.Status(v.Status), ChangedAt: v.ChangedAt.AsTime()}
	}
	return out, nil
}
