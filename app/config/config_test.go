package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoad(t *testing.T) {
	for _, name := range []string{
		"HTTP_ADDR", "GRPC_ADDR", "AUTH_LOGIN", "JWT_TTL",
		"WORKERS", "QUEUE_SIZE", "DB_TIMEOUT", "SHUTDOWN_TIMEOUT",
		"RECEIPT_DELAY", "RECEIPT_RPC_TIMEOUT",
	} {
		t.Setenv(name, "")
	}
	c, err := Load()
	require.NoError(t, err)
	require.Equal(t, 3, c.Workers)
	require.Equal(t, 32, c.Queue)
	require.Equal(t, 3*time.Second, c.DBTimeout)
	require.Equal(t, 8*time.Second, c.Shutdown)
	require.Equal(t, "127.0.0.1:8080", c.HTTP)
	t.Setenv("HTTP_ADDR", "127.0.0.1:18080")
	t.Setenv("WORKERS", "8")
	t.Setenv("QUEUE_SIZE", "1")
	t.Setenv("DB_TIMEOUT", "250ms")
	c, err = Load()
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1:18080", c.HTTP)
	require.Equal(t, 8, c.Workers)
	require.Equal(t, 1, c.Queue)
	require.Equal(t, 250*time.Millisecond, c.DBTimeout)
	for k, v := range map[string]string{
		"WORKERS":             "129",
		"QUEUE_SIZE":          "-1",
		"DB_TIMEOUT":          "5",
		"RECEIPT_DELAY":       "-1ms",
		"SHUTDOWN_TIMEOUT":    "0",
		"JWT_TTL":             "invalid",
		"RECEIPT_RPC_TIMEOUT": "0s",
	} {
		t.Run(k, func(t *testing.T) {
			t.Setenv(k, v)
			_, err := Load()
			require.ErrorContains(t, err, k)
		})
	}
}
