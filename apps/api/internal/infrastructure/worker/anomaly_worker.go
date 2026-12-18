package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/serverlock"
)

// AnomalyScanner runs every organisation's anomaly rules and notifies the
// administrators about new findings.
type AnomalyScanner interface {
	ScanAndNotify(ctx context.Context) (int, error)
}

// AnomalyWorker runs the anomaly scan on an interval. The scan is advisory, so a
// failed run is logged and retried on the next tick rather than escalated.
type AnomalyWorker struct {
	scanner  AnomalyScanner
	lockSvc  *serverlock.Service
	logger   *slog.Logger
	stopCh   chan struct{}
	doneCh   chan struct{}
	interval time.Duration
}

// NewAnomalyWorker creates an AnomalyWorker.
func NewAnomalyWorker(scanner AnomalyScanner, lockSvc *serverlock.Service, logger *slog.Logger, interval time.Duration) *AnomalyWorker {
	if interval <= 0 {
		interval = 15 * time.Minute
	}

	return &AnomalyWorker{
		scanner:  scanner,
		lockSvc:  lockSvc,
		logger:   logger,
		interval: interval,
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
	}
}

// Start begins the worker loop.
func (w *AnomalyWorker) Start() {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				// run() already closed doneCh, so restarting would close it twice.
				if w.logger != nil {
					w.logger.Error("anomaly worker panicked, stopped", "panic", r)
				}
			}
		}()
		w.run()
	}()
	if w.logger != nil {
		w.logger.Info("anomaly worker started", "interval", w.interval.String())
	}
}

// Stop halts the worker and waits for its loop to exit.
func (w *AnomalyWorker) Stop() {
	close(w.stopCh)
	<-w.doneCh
}

// Healthy reports whether the worker has not yet been stopped.
func (w *AnomalyWorker) Healthy() bool {
	select {
	case <-w.doneCh:
		return false
	default:
		return true
	}
}

func (w *AnomalyWorker) run() {
	defer close(w.doneCh)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-w.stopCh:
			return
		case <-ticker.C:
			w.scan()
		}
	}
}

func (w *AnomalyWorker) scan() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if w.lockSvc != nil {
		acquired, err := w.lockSvc.Acquire(ctx, "anomaly-scan", "primary", w.interval)
		if err != nil || !acquired {
			return
		}
		defer func() { _ = w.lockSvc.Release(ctx, "anomaly-scan", "primary") }()
	}

	notified, err := w.scanner.ScanAndNotify(ctx)
	if err != nil {
		if w.logger != nil {
			w.logger.Error("anomaly scan failed", "error", err)
		}

		return
	}
	if notified > 0 && w.logger != nil {
		w.logger.Info("anomaly scan notified administrators", "notices", notified)
	}
}
