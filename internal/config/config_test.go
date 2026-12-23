package config

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoadOrders(t *testing.T) {
	for _, name := range []string{
		"DATABASE_URL", "DB_PASSWORD_FILE", "JWT_SECRET", "JWT_SECRET_FILE",
		"HTTP_ADDR", "GRPC_ADDR", "AUTH_LOGIN", "JWT_TTL",
		"WORKERS", "QUEUE_SIZE", "DB_TIMEOUT", "SHUTDOWN_TIMEOUT",
		"RECEIPT_DELAY", "RECEIPT_RPC_TIMEOUT",
	} {
		t.Setenv(name, "")
	}
	c, err := LoadOrders()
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
	c, err = LoadOrders()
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
			_, err := LoadOrders()
			require.ErrorContains(t, err, k)
		})
	}
}

func TestGatewayDoesNotNeedOrderSettings(t *testing.T) {
	t.Setenv("HTTP_ADDR", "127.0.0.1:8083")
	t.Setenv("JWT_SECRET", "test-key")
	t.Setenv("JWT_TTL", "15m")
	t.Setenv("SHUTDOWN_TIMEOUT", "5s")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DB_PASSWORD_FILE", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("WORKERS", "invalid")
	c, err := LoadHTTP()
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1:8083", c.HTTP)
	require.Equal(t, "test-key", c.Secret)
	require.Equal(t, 5*time.Second, c.Shutdown)
}

func TestLoadSecretsFromFiles(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "jwt")
	password := filepath.Join(dir, "password")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("JWT_SECRET_FILE", key)
	t.Setenv("DB_PASSWORD_FILE", password)

	_, err := LoadOrders()
	require.ErrorIs(t, err, os.ErrNotExist)
	require.NoError(t, os.WriteFile(password, []byte("pass@word:/?#\n"), 0600))
	require.NoError(t, os.WriteFile(key, []byte("\n"), 0600))
	_, err = LoadOrders()
	require.ErrorContains(t, err, "empty secret file")

	require.NoError(t, os.WriteFile(key, []byte("test-key\n"), 0600))
	c, err := LoadOrders()
	require.NoError(t, err)
	require.Equal(t, "test-key", c.Secret)
	u, err := url.Parse(c.DSN)
	require.NoError(t, err)
	require.Equal(t, "db:5432", u.Host)
	require.Equal(t, "/orders", u.Path)
	require.Equal(t, "orders", u.User.Username())
	got, ok := u.User.Password()
	require.True(t, ok)
	require.Equal(t, "pass@word:/?#", got)
}

func TestLoadPrefersEnvironmentToFiles(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	t.Setenv("JWT_SECRET_FILE", missing)
	t.Setenv("DB_PASSWORD_FILE", missing)
	t.Setenv("JWT_SECRET", "test-key")
	t.Setenv("DATABASE_URL", "postgres://localhost/orders_test")
	c, err := LoadOrders()
	require.NoError(t, err)
	require.Equal(t, "test-key", c.Secret)
	require.Equal(t, "postgres://localhost/orders_test", c.DSN)
}
