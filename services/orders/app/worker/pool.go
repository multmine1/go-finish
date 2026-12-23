package worker

import (
	"context"
	"log/slog"
	"sync"
)

type Pool struct {
	mu     sync.Mutex
	closed bool
	jobs   chan int64
	done   chan struct{}
	cancel context.CancelFunc
	log    *slog.Logger
}

type Job func(ctx context.Context, workerID int, orderID int64)

func New(parent context.Context, workers, capacity int, log *slog.Logger, job Job) *Pool {
	ctx, cancel := context.WithCancel(parent)
	p := &Pool{jobs: make(chan int64, capacity), done: make(chan struct{}), cancel: cancel, log: log}
	var wg sync.WaitGroup
	for i := 1; i <= workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case id, ok := <-p.jobs:
					if !ok || ctx.Err() != nil {
						return
					}
					job(ctx, i, id)
				}
			}
		}()
	}
	go func() { wg.Wait(); close(p.done) }()
	return p
}

func (p *Pool) Submit(id int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		select {
		case <-p.done:
			p.closed = true
		default:
			select {
			case p.jobs <- id:
				return
			default:
			}
		}
	}
	p.log.Warn("receipt skipped", "order_id", id, "reason", "queue full or stopped")
}

func (p *Pool) Stop(ctx context.Context) error {
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		close(p.jobs)
	}
	p.mu.Unlock()
	defer p.cancel()
	select {
	case <-p.done:
		return nil
	case <-ctx.Done():
		p.cancel()
		<-p.done
		return ctx.Err()
	}
}
