package main

import (
	"log/slog"
	"os"
	"time"

	"example.com/order-service/internal/config"
	"example.com/order-service/internal/grpcserver"
	"example.com/order-service/internal/receipt"
	"example.com/order-service/services/receipts/app"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	delay, err := config.Duration("RECEIPT_DELAY", 350*time.Millisecond)
	if err != nil {
		log.Error("invalid receipt delay", "error", err)
		os.Exit(1)
	}
	server := app.NewServer(receipt.Local(log, delay))
	if err := grpcserver.Run(server); err != nil {
		log.Error("receipt service stopped", "error", err)
		os.Exit(1)
	}
}
