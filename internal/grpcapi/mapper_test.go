package grpcapi

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"example.com/order-service/internal/order"
)

func TestMapping(t *testing.T) {
	for _, v := range []struct {
		err  error
		code codes.Code
	}{
		{context.Canceled, codes.Canceled},
		{context.DeadlineExceeded, codes.DeadlineExceeded},
		{order.ErrOrderNotFound, codes.NotFound},
		{order.ErrInvalidOrder, codes.InvalidArgument},
		{order.ErrInvalidStatusTransition, codes.FailedPrecondition},
	} {
		wire := rpcError(fmt.Errorf("private: %w", v.err))
		require.Equal(t, v.code, status.Code(wire))
		require.ErrorIs(t, domainErr(wire), v.err)
		require.NotContains(t, wire.Error(), "private")
	}
	require.NoError(t, rpcError(nil))
	unknown := rpcError(errors.New("db details"))
	require.NotContains(t, unknown.Error(), "db details")
	require.Equal(t, codes.Internal, status.Code(domainErr(unknown)))
}
