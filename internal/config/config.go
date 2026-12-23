package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type HTTPConfig struct {
	HTTP, Login, Hash, Secret string
	TTL, Shutdown             time.Duration
}

type OrdersConfig struct {
	HTTPConfig
	GRPC, DSN, ReceiptAddr           string
	Workers, Queue                   int
	DBTimeout, ReceiptTimeout, Delay time.Duration
}

func get(name, def string) string {
	if x := os.Getenv(name); x != "" {
		return x
	}
	return def
}

func GRPCAddr() string {
	return get("GRPC_ADDR", "127.0.0.1:9090")
}

func Duration(name string, fallback time.Duration) (time.Duration, error) {
	d, err := time.ParseDuration(get(name, fallback.String()))
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", name, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("invalid %s", name)
	}
	return d, nil
}

func LoadHTTP() (HTTPConfig, error) {
	c := HTTPConfig{
		HTTP:   get("HTTP_ADDR", "127.0.0.1:8080"),
		Login:  get("AUTH_LOGIN", "student"),
		Hash:   os.Getenv("AUTH_PASSWORD_HASH"),
		Secret: os.Getenv("JWT_SECRET"),
	}
	var err error
	if file := os.Getenv("JWT_SECRET_FILE"); c.Secret == "" && file != "" {
		c.Secret, err = readSecret(file)
		if err != nil {
			return HTTPConfig{}, err
		}
	}
	c.TTL, err = Duration("JWT_TTL", 15*time.Minute)
	if err != nil {
		return HTTPConfig{}, err
	}
	c.Shutdown, err = Duration("SHUTDOWN_TIMEOUT", 8*time.Second)
	if err != nil {
		return HTTPConfig{}, err
	}
	return c, nil
}

func LoadOrders() (OrdersConfig, error) {
	http, err := LoadHTTP()
	if err != nil {
		return OrdersConfig{}, err
	}
	dsn, err := DatabaseURL()
	if err != nil {
		return OrdersConfig{}, err
	}
	c := OrdersConfig{
		HTTPConfig:  http,
		ReceiptAddr: os.Getenv("RECEIPT_ADDR"),
		GRPC:        GRPCAddr(),
		DSN:         dsn,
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
			return OrdersConfig{}, fmt.Errorf("invalid %s: %w", opt.name, err)
		}
		if n < 1 || n > opt.limit {
			return OrdersConfig{}, fmt.Errorf("invalid %s", opt.name)
		}
		*opt.dst = n
	}
	c.DBTimeout, err = Duration("DB_TIMEOUT", 3*time.Second)
	if err != nil {
		return OrdersConfig{}, err
	}
	c.ReceiptTimeout, err = Duration("RECEIPT_RPC_TIMEOUT", 2*time.Second)
	if err != nil {
		return OrdersConfig{}, err
	}
	c.Delay, err = Duration("RECEIPT_DELAY", 350*time.Millisecond)
	if err != nil {
		return OrdersConfig{}, err
	}
	return c, nil
}
