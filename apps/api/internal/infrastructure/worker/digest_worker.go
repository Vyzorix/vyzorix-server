package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/serverlock"
)

// DigestFlusher sends every notification digest whose window has closed.
type DigestFlusher interface {
	FlushDigests(ctx context.Context, now time.Time) (int, error)
}

// DigestWorker runs the digest flush on a short interval. The window itself is
// per member, so the worker only has to look often enough to be timely.
type DigestWorker struct {
	flusher  DigestFlusher
	lockSvc  *serverlock.Service
	logger   *slog.Logger
	stopCh   chan struct{}
	doneCh   chan struct{}
	interval time.Duration
}

// NewDigestWorker creates a DigestWorker.
func NewDigestWorker(flusher DigestFlusher, lockSvc *serverlock.Service, logger *slog.Logger, interval time.Duration) *DigestWorker {
	if interval <= 0 {
		interval = time.Minute
	}

	return &DigestWorker{
		flusher:  flusher,
		lockSvc:  lockSvc,
		logger:   logger,
		interval: interval,
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
	}
}

// Start begins the worker loop.
func (w *DigestWorker) Start() {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				// run() already closed doneCh on its way out, so restarting would close
				// it a second time and panic. Report and stay stopped; Healthy() then
				// tells the supervisor the worker needs replacing.
				if w.logger != nil {
					w.logger.Error("digest worker panicked, stopped", "panic", r)
				}
			}
		}()
		w.run()
	}()
	if w.logger != nil {
		w.logger.Info("digest worker started", "interval", w.interval.String())
	}
}

// Stop halts the worker and waits for its loop to exit.
func (w *DigestWorker) Stop() {
	close(w.stopCh)
	<-w.doneCh
}

// Healthy reports whether the worker has not yet been stopped.
func (w *DigestWorker) Healthy() bool {
	select {
	case <-w.doneCh:
		return false
	default:
		return true
	}
}

func (w *DigestWorker) run() {
	defer close(w.doneCh)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-w.stopCh:
			return
		case <-ticker.C:
			w.flush()
		}
	}
}

func (w *DigestWorker) flush() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if w.lockSvc != nil {
		acquired, err := w.lockSvc.Acquire(ctx, "digest-worker", "primary", w.interval)
		if err != nil || !acquired {
			return
		}
		defer func() { _ = w.lockSvc.Release(ctx, "digest-worker", "primary") }()
	}

	sent, err := w.flusher.FlushDigests(ctx, time.Now())
	if err != nil {
		if w.logger != nil {
			w.logger.Error("digest flush failed", "error", err)
		}

		return
	}
	if sent > 0 && w.logger != nil {
		w.logger.Info("digest flush complete", "digests_sent", sent)
	}
}
