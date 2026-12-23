package receipt

import (
	"context"
	"log/slog"
	"time"
)

func Local(log *slog.Logger, delay time.Duration) func(context.Context, int, int64) {
	return func(ctx context.Context, workerID int, id int64) {
		logger := log.With("worker_id", workerID, "order_id", id)
		logger.Info("receipt started")
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
			logger.Info("receipt ready")
		case <-ctx.Done():
			logger.Warn("receipt cancelled")
		}
	}
}
