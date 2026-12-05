package notifications

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/alert"
	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
)

// AlertNotifierAdapter routes alert notifications through notification
// policies to contact points. It implements alert.Notifier.
type AlertNotifierAdapter struct {
	dispatcher  *Dispatcher
	router      *Router
	escalations *EscalationRunner
}

// NewAlertNotifierAdapter creates an AlertNotifierAdapter. router may be nil,
// in which case every enabled contact point receives the notification. The
// optional escalation runner handles policies that page an on-call chain.
func NewAlertNotifierAdapter(dispatcher *Dispatcher, router *Router, escalations ...*EscalationRunner) *AlertNotifierAdapter {
	adapter := &AlertNotifierAdapter{dispatcher: dispatcher, router: router}
	if len(escalations) > 0 {
		adapter.escalations = escalations[0]
	}
	return adapter
}

// Notify selects destinations for the transition and dispatches the message.
//
// When no routing policies are configured the legacy behaviour is kept: every
// enabled contact point of the org receives the notification. When policies
// exist, only the first match's destinations receive it.
func (a *AlertNotifierAdapter) Notify(ctx context.Context, n *alert.Notification) error {
	if a.dispatcher == nil {
		return nil
	}
	severity := n.Rule.Severity.Effective()
	labels := n.Rule.MergedLabels(n.Transition.Labels)
	msg := buildAlertMessage(n, severity, labels)
	labelsHash := alert.LabelsHash(n.Transition.Labels)

	if n.Transition.Resolved() && a.escalations != nil {
		_ = a.escalations.Cancel(ctx, n.Rule.OrgID, n.Rule.ID, labelsHash)
	}

	if a.router != nil {
		policy, matched, err := a.router.Match(ctx, n.Rule.OrgID, n.Rule.ID, string(severity), labels)
		if err != nil {
			return fmt.Errorf("route alert notification: %w", err)
		}
		if matched {
			if policy == nil {
				return nil
			}
			if policy.EscalationPolicyID != "" && a.escalations != nil {
				at := n.Transition.At
				if at.IsZero() {
					at = time.Now()
				}
				return a.escalations.Start(ctx, n.Rule.OrgID, n.Rule.ID, labelsHash, policy.EscalationPolicyID, msg, at)
			}
			pointIDs := policy.DedupedContactPointIDs()
			if len(pointIDs) == 0 {
				return nil
			}
			if _, err := a.dispatcher.SendToPointIDs(ctx, n.Rule.OrgID, pointIDs, msg); err != nil {
				return fmt.Errorf("dispatch routed alert notification: %w", err)
			}
			return nil
		}
	}

	if _, err := a.dispatcher.Send(ctx, n.Rule.OrgID, msg); err != nil {
		return fmt.Errorf("dispatch alert notification: %w", err)
	}
	return nil
}

func buildAlertMessage(n *alert.Notification, severity alert.Severity, labels map[string]string) *notificationdomain.Message {
	rule := n.Rule
	tr := n.Transition

	subject := fmt.Sprintf("[%s][%s] %s", severity, tr.To, rule.Name)
	body := fmt.Sprintf("Metric %s %s %v (threshold %v) → %s; value %v",
		rule.Metric, rule.Condition, rule.Threshold, rule.Threshold, tr.To, tr.Value)
	if tr.Reason != "" {
		body += fmt.Sprintf("; %s", tr.Reason)
	}
	if len(labels) > 0 {
		body += fmt.Sprintf("; labels %s", formatLabels(labels))
	}

	data := map[string]string{
		"ruleId":    rule.ID,
		"ruleName":  rule.Name,
		"orgId":     rule.OrgID,
		"metric":    string(rule.Metric),
		"condition": string(rule.Condition),
		"threshold": fmt.Sprintf("%v", rule.Threshold),
		"value":     fmt.Sprintf("%v", tr.Value),
		"fromState": string(tr.From),
		"toState":   string(tr.To),
		"severity":  string(severity),
		"reason":    tr.Reason,
	}
	for key, value := range labels {
		data["label."+key] = value
	}
	for key, value := range rule.Annotations {
		data["annotation."+key] = value
	}

	return &notificationdomain.Message{
		Subject: subject,
		Body:    body,
		Event:   string(tr.To),
		Data:    data,
	}
}

// formatLabels renders labels deterministically for message bodies.
func formatLabels(labels map[string]string) string {
	keys := make([]string, 0, len(labels))
	for key := range labels {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := ""
	for i, key := range keys {
		if i > 0 {
			out += ", "
		}
		out += key + "=" + labels[key]
	}
	return out
}
