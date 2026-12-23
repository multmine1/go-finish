package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	migrations "example.com/order-service/init"
	"example.com/order-service/internal/config"
	"example.com/order-service/services/orders/app/database/postgres"
)

func main() {
	if len(os.Args) != 2 || (os.Args[1] == "down" && os.Getenv("ALLOW_DOWN") != "yes") {
		slog.Error("usage: migrate up | ALLOW_DOWN=yes migrate down (test DB only)")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn, err := config.DatabaseURL()
	if err != nil {
		slog.Error("read database settings", "error", err)
		os.Exit(1)
	}
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		slog.Error("cannot connect to DATABASE_URL")
		os.Exit(1)
	}
	err = migrations.Run(ctx, db, os.Args[1])
	err = errors.Join(err, db.Close())
	if err != nil {
		slog.Error("migration failed", "error", err)
		os.Exit(1)
	}
	slog.Info("migration complete", "action", os.Args[1])
}
