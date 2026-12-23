package shop

import (
	"context"
	"sort"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	orders "example.com/order-service/gen/orders/v1"
	pb "example.com/order-service/gen/shop/v1"
)

type Catalog struct{ pb.UnimplementedCatalogServer }

func (*Catalog) Products(context.Context, *emptypb.Empty) (*pb.ProductList, error) {
	return &pb.ProductList{Products: []*pb.Product{{Sku: "keyboard", Name: "Keyboard", Price: 500}, {Sku: "mouse", Name: "Mouse", Price: 250}}}, nil
}

type Cart struct {
	pb.UnimplementedCartServer
	catalog pb.CatalogClient
	orders  orders.OrderServiceClient
	mu      sync.Mutex
	busy    bool
	lines   map[string]int64
}

func NewCart(catalog pb.CatalogClient, client orders.OrderServiceClient) *Cart {
	return &Cart{catalog: catalog, orders: client, lines: make(map[string]int64)}
}
func (c *Cart) snapshot() *pb.Basket {
	b := &pb.Basket{}
	for sku, n := range c.lines {
		b.Lines = append(b.Lines, &pb.Line{Sku: sku, Quantity: n})
	}
	sort.Slice(b.Lines, func(i, j int) bool { return b.Lines[i].Sku < b.Lines[j].Sku })
	return b
}
func (c *Cart) Get(context.Context, *emptypb.Empty) (*pb.Basket, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshot(), nil
}
func (c *Cart) Put(ctx context.Context, in *pb.Line) (*pb.Basket, error) {
	if in.Sku == "" || in.Quantity < 0 || in.Quantity > 1000 {
		return nil, status.Error(codes.InvalidArgument, "invalid line")
	}
	products, err := c.catalog.Products(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, err
	}
	for _, product := range products.Products {
		if product.Sku == in.Sku {
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.busy {
				return nil, status.Error(codes.Aborted, "checkout in progress")
			}
			if in.Quantity == 0 {
				delete(c.lines, in.Sku)
			} else {
				c.lines[in.Sku] = in.Quantity
			}
			return c.snapshot(), nil
		}
	}
	return nil, status.Error(codes.NotFound, "unknown sku")
}
func (c *Cart) Checkout(ctx context.Context, _ *emptypb.Empty) (*orders.Order, error) {
	c.mu.Lock()
	if c.busy || len(c.lines) == 0 {
		c.mu.Unlock()
		return nil, status.Error(codes.Aborted, "cart empty or busy")
	}
	c.busy = true
	basket := c.snapshot()
	c.mu.Unlock()
	committed := false
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if committed {
			clear(c.lines)
		}
		c.busy = false
	}()
	products, err := c.catalog.Products(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, err
	}
	index := make(map[string]*pb.Product)
	for _, p := range products.Products {
		index[p.Sku] = p
	}
	in := &orders.CreateOrderRequest{}
	for _, line := range basket.Lines {
		p := index[line.Sku]
		if p == nil {
			return nil, status.Error(codes.NotFound, "product unavailable")
		}
		in.Items = append(in.Items, &orders.Item{Name: p.Name, Price: p.Price, Quantity: line.Quantity})
	}
	md := metadata.ValueFromIncomingContext(ctx, "authorization")
	if len(md) != 1 {
		return nil, status.Error(codes.Unauthenticated, "missing authorization")
	}
	v, err := c.orders.CreateOrder(metadata.AppendToOutgoingContext(ctx, "authorization", md[0]), in)
	committed = err == nil
	return v, err
}
