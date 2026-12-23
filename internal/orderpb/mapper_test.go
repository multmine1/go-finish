package orderpb

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "example.com/order-service/gen/orders/v1"
	"example.com/order-service/internal/models"
)

func TestRPCErrorMapping(t *testing.T) {
	for _, v := range []struct {
		err  error
		code codes.Code
	}{
		{context.Canceled, codes.Canceled},
		{context.DeadlineExceeded, codes.DeadlineExceeded},
		{models.ErrOrderNotFound, codes.NotFound},
		{models.ErrInvalidOrder, codes.InvalidArgument},
		{models.ErrInvalidStatusTransition, codes.FailedPrecondition},
	} {
		wire := RPCError(fmt.Errorf("private: %w", v.err))
		require.Equal(t, v.code, status.Code(wire))
		require.ErrorIs(t, DomainError(wire), v.err)
		require.NotContains(t, wire.Error(), "private")
	}
	require.NoError(t, RPCError(nil))
	unknown := RPCError(errors.New("db details"))
	require.NotContains(t, unknown.Error(), "db details")
	require.Equal(t, codes.Internal, status.Code(DomainError(unknown)))
}

func TestDecodeMissingOrderOrTimestamp(t *testing.T) {
	for _, response := range []*pb.Order{nil, {Id: 1}} {
		_, err := Decode(response, nil)
		require.Error(t, err)
	}
}
