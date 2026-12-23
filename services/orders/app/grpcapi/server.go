package grpcapi

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "example.com/order-service/gen/orders/v1"
	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/models"
	"example.com/order-service/internal/orderpb"
)

type server struct {
	pb.UnimplementedOrderServiceServer
	svc models.Service
}

func New(svc models.Service, tokens *auth.Manager, log *slog.Logger) *grpc.Server {
	interceptor := func(ctx context.Context, req any, info *grpc.UnaryServerInfo,
		next grpc.UnaryHandler) (resp any, err error) {
		start := time.Now()
		defer func() {
			if recover() != nil {
				resp = nil
				err = status.Error(codes.Internal, "internal server error")
			}
			log.Info("grpc", "method", info.FullMethod, "status", status.Code(err).String(), "duration", time.Since(start))
		}()
		if info.FullMethod != healthpb.Health_Check_FullMethodName {
			values := metadata.ValueFromIncomingContext(ctx, "authorization")
			if len(values) != 1 || !tokens.Valid(values[0]) {
				return nil, status.Error(codes.Unauthenticated, "valid bearer token required")
			}
		}
		return next(ctx, req)
	}
	srv := grpc.NewServer(grpc.MaxRecvMsgSize(1<<20), grpc.UnaryInterceptor(interceptor))
	pb.RegisterOrderServiceServer(srv, &server{svc: svc})
	healthpb.RegisterHealthServer(srv, health.NewServer())
	return srv
}

func (s *server) CreateOrder(ctx context.Context, in *pb.CreateOrderRequest) (*pb.Order, error) {
	v, err := s.svc.Create(ctx, models.CreateOrderInput{Items: orderpb.FromItems(in.Items)})
	if err != nil {
		return nil, orderpb.RPCError(err)
	}
	return orderpb.ToOrder(v), nil
}

func (s *server) GetOrder(ctx context.Context, in *pb.OrderID) (*pb.Order, error) {
	v, err := s.svc.GetByID(ctx, in.Id)
	if err != nil {
		return nil, orderpb.RPCError(err)
	}
	return orderpb.ToOrder(v), nil
}

func (s *server) UpdateStatus(ctx context.Context, in *pb.UpdateStatusRequest) (*pb.Order, error) {
	v, err := s.svc.UpdateStatus(ctx, in.Id, models.Status(in.Status))
	if err != nil {
		return nil, orderpb.RPCError(err)
	}
	return orderpb.ToOrder(v), nil
}

func (s *server) ListOrders(ctx context.Context, _ *emptypb.Empty) (*pb.OrderList, error) {
	list, err := s.svc.List(ctx)
	if err != nil {
		return nil, orderpb.RPCError(err)
	}
	out := &pb.OrderList{}
	for _, v := range list {
		out.Orders = append(out.Orders, orderpb.ToOrder(v))
	}
	return out, nil
}

func (s *server) GetOrderHistory(ctx context.Context, in *pb.OrderID) (*pb.History, error) {
	events, err := s.svc.History(ctx, in.Id)
	if err != nil {
		return nil, orderpb.RPCError(err)
	}
	out := &pb.History{}
	for _, e := range events {
		out.Changes = append(out.Changes, &pb.StatusChange{Status: string(e.Status), ChangedAt: timestamppb.New(e.ChangedAt)})
	}
	return out, nil
}
