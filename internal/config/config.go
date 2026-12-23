package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type HTTPConfig struct {
	HTTP, Login, Hash, Secret     string
	TTL, Shutdown                 time.Duration
	ReadHeader, Read, Write, Idle time.Duration
}

type OrdersConfig struct {
	HTTPConfig
	GRPC, DSN, ReceiptAddr           string
	Workers, Queue                   int
	DBTimeout, ReceiptTimeout, Delay time.Duration
}

func Duration(name string) (time.Duration, error) {
	d, err := time.ParseDuration(os.Getenv(name))
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid %s", name)
	}
	return d, nil
}

func LoadHTTP() (HTTPConfig, error) {
	c := HTTPConfig{HTTP: os.Getenv("HTTP_ADDR"), Login: os.Getenv("AUTH_LOGIN")}
	if c.HTTP == "" {
		return HTTPConfig{}, fmt.Errorf("HTTP_ADDR is required")
	}
	if c.Login == "" {
		return HTTPConfig{}, fmt.Errorf("AUTH_LOGIN is required")
	}
	var err error
	c.Secret, err = secret("JWT_SECRET")
	if err != nil {
		return HTTPConfig{}, err
	}
	c.Hash, err = secret("AUTH_PASSWORD_HASH")
	if err != nil {
		return HTTPConfig{}, err
	}
	for _, opt := range []struct {
		name string
		dst  *time.Duration
	}{
		{"JWT_TTL", &c.TTL},
		{"SHUTDOWN_TIMEOUT", &c.Shutdown},
		{"HTTP_READ_HEADER_TIMEOUT", &c.ReadHeader},
		{"HTTP_READ_TIMEOUT", &c.Read},
		{"HTTP_WRITE_TIMEOUT", &c.Write},
		{"HTTP_IDLE_TIMEOUT", &c.Idle},
	} {
		*opt.dst, err = Duration(opt.name)
		if err != nil {
			return HTTPConfig{}, err
		}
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
	c := OrdersConfig{HTTPConfig: http, ReceiptAddr: os.Getenv("RECEIPT_ADDR"), GRPC: os.Getenv("GRPC_ADDR"), DSN: dsn}
	if c.GRPC == "" {
		return OrdersConfig{}, fmt.Errorf("GRPC_ADDR is required")
	}
	for _, opt := range []struct {
		name  string
		dst   *int
		limit int
	}{
		{"WORKERS", &c.Workers, 128},
		{"QUEUE_SIZE", &c.Queue, 100000},
	} {
		n, err := strconv.Atoi(os.Getenv(opt.name))
		if err != nil || n < 1 || n > opt.limit {
			return OrdersConfig{}, fmt.Errorf("invalid %s", opt.name)
		}
		*opt.dst = n
	}
	c.DBTimeout, err = Duration("DB_TIMEOUT")
	if err != nil {
		return OrdersConfig{}, err
	}
	c.ReceiptTimeout, err = Duration("RECEIPT_RPC_TIMEOUT")
	if err != nil {
		return OrdersConfig{}, err
	}
	c.Delay, err = Duration("RECEIPT_DELAY")
	if err != nil {
		return OrdersConfig{}, err
	}
	return c, nil
}
