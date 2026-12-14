package worker

import (
	"context"
	"log/slog"
	"time"

	socialapp "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/social"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/serverlock"
)

// SocialPublisherWorker publishes due social posts. The per-post claim makes it
// safe to run on every instance; the lock only reduces duplicated work.
type SocialPublisherWorker struct {
	service  *socialapp.Service
	lockSvc  *serverlock.Service
	logger   *slog.Logger
	stopCh   chan struct{}
	doneCh   chan struct{}
	interval time.Duration
}

// NewSocialPublisherWorker creates the worker.
func NewSocialPublisherWorker(service *socialapp.Service, lockSvc *serverlock.Service, logger *slog.Logger, interval time.Duration) *SocialPublisherWorker {
	if logger == nil {
		logger = slog.Default()
	}

	return &SocialPublisherWorker{
		service:  service,
		lockSvc:  lockSvc,
		logger:   logger,
		interval: interval,
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
	}
}

// Start begins the background loop.
func (w *SocialPublisherWorker) Start() {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				w.logger.Error("social publisher worker panicked, restarting", "panic", r)
				w.Start()
			}
		}()
		w.run()
	}()
	w.logger.Info("social publisher worker started", "interval", w.interval.String())
}

// Stop shuts the worker down.
func (w *SocialPublisherWorker) Stop() {
	close(w.stopCh)
	<-w.doneCh
	w.logger.Info("social publisher worker stopped")
}

func (w *SocialPublisherWorker) run() {
	defer close(w.doneCh)
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-w.stopCh:
			return
		case <-ticker.C:
			w.publishDue()
		}
	}
}

func (w *SocialPublisherWorker) publishDue() {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if w.lockSvc != nil {
		acquired, err := w.lockSvc.Acquire(ctx, "social-publisher-worker", "primary", w.interval)
		if err != nil || !acquired {
			return
		}
		defer func() { _ = w.lockSvc.Release(ctx, "social-publisher-worker", "primary") }()
	}

	published, err := w.service.RunDue(ctx)
	if err != nil {
		w.logger.Error("social publisher run failed", "error", err)
		return
	}
	if published > 0 {
		w.logger.Info("social posts published", "count", published)
	}
}

// Healthy reports whether the worker is still running.
func (w *SocialPublisherWorker) Healthy() bool {
	select {
	case <-w.doneCh:
		return false
	default:
		return true
	}
}
