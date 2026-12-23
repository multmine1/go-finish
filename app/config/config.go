package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	ReceiptAddr                string
	ReceiptTimeout             time.Duration
	GRPC                       string
	Login, Hash, Secret        string
	TTL                        time.Duration
	HTTP, DSN                  string
	Workers, Queue             int
	DBTimeout, Shutdown, Delay time.Duration
}

func get(name, def string) string {
	if x := os.Getenv(name); x != "" {
		return x
	}
	return def
}

func Load() (Config, error) {
	dsn, err := DatabaseURL()
	if err != nil {
		return Config{}, err
	}
	c := Config{
		ReceiptAddr: os.Getenv("RECEIPT_ADDR"),
		HTTP:        get("HTTP_ADDR", "127.0.0.1:8080"),
		GRPC:        get("GRPC_ADDR", "127.0.0.1:9090"),
		DSN:         dsn,
		Login:       get("AUTH_LOGIN", "student"),
		Hash:        os.Getenv("AUTH_PASSWORD_HASH"),
		Secret:      os.Getenv("JWT_SECRET"),
	}
	if file := os.Getenv("JWT_SECRET_FILE"); c.Secret == "" && file != "" {
		c.Secret, err = readSecret(file)
		if err != nil {
			return Config{}, err
		}
	}
	for _, opt := range []struct {
		name, def string
		dst       *int
		limit     int
	}{
		{"WORKERS", "3", &c.Workers, 128},
		{"QUEUE_SIZE", "32", &c.Queue, 100000},
	} {
		n, err := strconv.Atoi(get(opt.name, opt.def))
		if err != nil {
			return Config{}, fmt.Errorf("invalid %s: %w", opt.name, err)
		}
		if n < 1 || n > opt.limit {
			return Config{}, fmt.Errorf("invalid %s", opt.name)
		}
		*opt.dst = n
	}
	for _, opt := range []struct {
		name, def string
		dst       *time.Duration
	}{
		{"RECEIPT_RPC_TIMEOUT", "2s", &c.ReceiptTimeout},
		{"JWT_TTL", "15m", &c.TTL},
		{"DB_TIMEOUT", "3s", &c.DBTimeout},
		{"SHUTDOWN_TIMEOUT", "8s", &c.Shutdown},
		{"RECEIPT_DELAY", "350ms", &c.Delay},
	} {
		d, err := time.ParseDuration(get(opt.name, opt.def))
		if err != nil {
			return Config{}, fmt.Errorf("invalid %s: %w", opt.name, err)
		}
		if d <= 0 {
			return Config{}, fmt.Errorf("invalid %s", opt.name)
		}
		*opt.dst = d
	}
	return c, nil
}
