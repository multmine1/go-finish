package config

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func settings(t *testing.T) {
	t.Helper()
	for key, value := range map[string]string{
		"DATABASE_URL": "postgres://localhost/orders_test", "JWT_SECRET": "test-key",
		"AUTH_PASSWORD_HASH": "test-hash", "AUTH_LOGIN": "tester",
		"HTTP_ADDR": "127.0.0.1:8080", "GRPC_ADDR": "127.0.0.1:9090", "JWT_TTL": "15m",
		"WORKERS": "3", "QUEUE_SIZE": "32", "DB_TIMEOUT": "3s", "SHUTDOWN_TIMEOUT": "8s",
		"RECEIPT_DELAY": "350ms", "RECEIPT_RPC_TIMEOUT": "2s",
		"HTTP_READ_HEADER_TIMEOUT": "5s", "HTTP_READ_TIMEOUT": "10s",
		"HTTP_WRITE_TIMEOUT": "15s", "HTTP_IDLE_TIMEOUT": "60s",
		"DB_USER": "test_user", "DB_NAME": "test_db", "DB_ADDR": "postgres:5544",
		"JWT_SECRET_FILE": "", "DB_PASSWORD_FILE": "", "AUTH_PASSWORD_HASH_FILE": "",
	} {
		t.Setenv(key, value)
	}
}

func TestLoadOrders(t *testing.T) {
	settings(t)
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
		"AUTH_LOGIN":          "",
		"AUTH_PASSWORD_HASH":  "",
		"HTTP_READ_TIMEOUT":   "0s",
		"DATABASE_URL":        "",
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
	settings(t)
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
	settings(t)
	dir := t.TempDir()
	key := filepath.Join(dir, "jwt")
	password := filepath.Join(dir, "password")
	hash := filepath.Join(dir, "auth-hash")
	t.Setenv("AUTH_PASSWORD_HASH", "")
	t.Setenv("AUTH_PASSWORD_HASH_FILE", hash)
	require.NoError(t, os.WriteFile(hash, []byte("hash-from-file"), 0600))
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
	require.Equal(t, "hash-from-file", c.Hash)
	u, err := url.Parse(c.DSN)
	require.NoError(t, err)
	require.Equal(t, "postgres:5544", u.Host)
	require.Equal(t, "/test_db", u.Path)
	require.Equal(t, "test_user", u.User.Username())
	got, ok := u.User.Password()
	require.True(t, ok)
	require.Equal(t, "pass@word:/?#", got)
}

func TestLoadPrefersEnvironmentToFiles(t *testing.T) {
	settings(t)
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
