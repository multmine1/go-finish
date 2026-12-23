package worker

import (
	"bytes"
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPoolLimitsWorkersAndSkipsFullQueue(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var logs bytes.Buffer
	var active, peak, done atomic.Int32
	started := make(chan struct{}, 4)
	release := make(chan struct{})
	p := New(ctx, 2, 1, slog.New(slog.NewJSONHandler(&logs, nil)), func(ctx context.Context, _ int, _ int64) {
		n := active.Add(1)
		defer active.Add(-1)
		for old := peak.Load(); n > old; old = peak.Load() {
			if peak.CompareAndSwap(old, n) {
				break
			}
		}
		started <- struct{}{}
		select {
		case <-release:
			done.Add(1)
		case <-ctx.Done():
		}
	})
	for i := range 2 {
		p.Submit(int64(i))
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("timed out waiting for job to start")
		}
	}
	p.Submit(3)
	p.Submit(4)
	close(release)
	require.NoError(t, p.Stop(ctx))
	require.EqualValues(t, 2, peak.Load())
	require.EqualValues(t, 3, done.Load())
	require.Contains(t, logs.String(), `"order_id":4`)
	p.Submit(5)
	require.NoError(t, p.Stop(ctx))
}

func TestPoolCancelsRunningJob(t *testing.T) {
	for _, parent := range []bool{true, false} {
		ctx, cancel := context.WithCancel(context.Background())
		started := make(chan struct{})
		p := New(ctx, 1, 1, slog.Default(), func(ctx context.Context, _ int, _ int64) { close(started); <-ctx.Done() })
		p.Submit(1)
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for job to start")
		}
		if parent {
			cancel()
		} else {
			expired, stop := context.WithCancel(context.Background())
			stop()
			require.ErrorIs(t, p.Stop(expired), context.Canceled)
			cancel()
		}
		select {
		case <-p.done:
		case <-time.After(time.Second):
			t.Fatal("worker did not stop after cancellation")
		}
	}
}
