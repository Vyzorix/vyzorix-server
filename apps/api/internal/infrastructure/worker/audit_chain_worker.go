package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/serverlock"
)

// AuditChainScanner verifies every organisation's audit chain and notifies the
// administrators whose chain has newly broken.
type AuditChainScanner interface {
	VerifyAllAuditChains(ctx context.Context) (int, error)
}

// AuditChainWorker runs the audit tamper-evidence verification on an interval.
// Verification is incremental, so a frequent tick is cheap; six hours is often
// enough to notice a break without reading a large trail on every tick.
type AuditChainWorker struct {
	scanner  AuditChainScanner
	lockSvc  *serverlock.Service
	logger   *slog.Logger
	stopCh   chan struct{}
	doneCh   chan struct{}
	interval time.Duration
}

// NewAuditChainWorker creates an AuditChainWorker.
func NewAuditChainWorker(scanner AuditChainScanner, lockSvc *serverlock.Service, logger *slog.Logger, interval time.Duration) *AuditChainWorker {
	if interval <= 0 {
		interval = 6 * time.Hour
	}

	return &AuditChainWorker{
		scanner:  scanner,
		lockSvc:  lockSvc,
		logger:   logger,
		interval: interval,
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
	}
}

// Start begins the worker loop.
func (w *AuditChainWorker) Start() {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				if w.logger != nil {
					w.logger.Error("audit chain worker panicked, stopped", "panic", r)
				}
			}
		}()
		w.run()
	}()
	if w.logger != nil {
		w.logger.Info("audit chain worker started", "interval", w.interval.String())
	}
}

// Stop halts the worker and waits for its loop to exit.
func (w *AuditChainWorker) Stop() {
	close(w.stopCh)
	<-w.doneCh
}

// Healthy reports whether the worker has not yet been stopped.
func (w *AuditChainWorker) Healthy() bool {
	select {
	case <-w.doneCh:
		return false
	default:
		return true
	}
}

func (w *AuditChainWorker) run() {
	defer close(w.doneCh)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-w.stopCh:
			return
		case <-ticker.C:
			w.verify()
		}
	}
}

func (w *AuditChainWorker) verify() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	if w.lockSvc != nil {
		acquired, err := w.lockSvc.Acquire(ctx, "audit-chain-verify", "primary", w.interval)
		if err != nil || !acquired {
			return
		}
		defer func() { _ = w.lockSvc.Release(ctx, "audit-chain-verify", "primary") }()
	}

	checked, err := w.scanner.VerifyAllAuditChains(ctx)
	if err != nil {
		if w.logger != nil {
			w.logger.Error("audit chain verification failed", "error", err)
		}

		return
	}
	if w.logger != nil {
		w.logger.Info("audit chain verification completed", "entries", checked)
	}
}
