package notifications

import (
	"context"
	"errors"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/alert"
)

// MultiNotifier fans a notification out to several notifiers. It lets the
// contact-point router and the legacy per-rule webhook coexist: a rule with a
// webhook URL still posts there, while policies decide the contact points.
type MultiNotifier struct {
	notifiers []alert.Notifier
}

// NewMultiNotifier creates a MultiNotifier, skipping nil entries.
func NewMultiNotifier(notifiers ...alert.Notifier) *MultiNotifier {
	kept := make([]alert.Notifier, 0, len(notifiers))
	for _, notifier := range notifiers {
		if notifier != nil {
			kept = append(kept, notifier)
		}
	}
	return &MultiNotifier{notifiers: kept}
}

// Notify calls every notifier and joins their errors; one failing destination
// must not stop the others.
func (m *MultiNotifier) Notify(ctx context.Context, n *alert.Notification) error {
	if m == nil {
		return nil
	}
	var errs []error
	for _, notifier := range m.notifiers {
		if err := notifier.Notify(ctx, n); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
