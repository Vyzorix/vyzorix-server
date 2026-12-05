package alert

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/alert"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/cache"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/metrics"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/uuid"
)

// DashboardBroadcaster is the websocket hub's broadcast surface; routes alert
// transitions to connected dashboards alongside webhook delivery.
type DashboardBroadcaster interface {
	BroadcastEvent(eventType string, data []byte) error
}

// StreamPublisher is the org-channel publish surface (live-channel pattern):
// alert transitions are routed to stream/<org>/alerts instead of raw broadcast.
type StreamPublisher interface {
	Publish(channel string, msg map[string]interface{})
}

// OrganizationEventPublisher fans an alert transition to org-event
// subscribers so the console can invalidate its alert queries in realtime.
type OrganizationEventPublisher interface {
	PublishOrganizationEvent(orgID string, data interface{})
}

// Annotator marks alert transitions on the estate timeline so users can
// correlate rollouts with failure spikes.
type Annotator interface {
	Annotate(ctx context.Context, rule *alert.Rule, transition *alert.Transition) error
}

// Evaluator advances the state machine of every enabled rule against the
// metric source, persists transition history, and emits notifications.
type Evaluator struct {
	rules          alert.Repository
	states         alert.StateRepository
	history        alert.HistoryRepository
	metrics        *MetricSource
	notifier       alert.Notifier
	hub            DashboardBroadcaster
	publisher      StreamPublisher
	orgEvents      OrganizationEventPublisher
	escalations    EscalationRunner
	silences       alert.SilenceRepository
	annotator      Annotator
	dashboardCache *cache.Section
	logger         *slog.Logger
}

func NewEvaluator(rules alert.Repository, states alert.StateRepository, history alert.HistoryRepository, metrics *MetricSource, notifier alert.Notifier, hub DashboardBroadcaster, logger *slog.Logger) *Evaluator {
	if logger == nil {
		logger = slog.Default()
	}
	return &Evaluator{rules: rules, states: states, history: history, metrics: metrics, notifier: notifier, hub: hub, logger: logger}
}

// SetAnnotator wires the timeline annotator for firing/resolved transitions.
func (e *Evaluator) SetAnnotator(a Annotator) {
	e.annotator = a
}

// SetDashboardCache wires the dashboard stats cache so firing/resolved
// transitions invalidate the org's dashboard stats entry.
func (e *Evaluator) SetDashboardCache(c *cache.Section) {
	e.dashboardCache = c
}

// SetStreamPublisher wires the org-channel publisher for alert transitions
// (replaces broadcast-to-all with scoped stream publish when set).
func (e *Evaluator) SetStreamPublisher(p StreamPublisher) {
	e.publisher = p
}

// SetOrganizationEventPublisher wires the org-event fan-out used by the client
// to refresh alert queries without polling.
func (e *Evaluator) SetOrganizationEventPublisher(p OrganizationEventPublisher) {
	e.orgEvents = p
}

// SetSilenceRepository wires dispatch suppression. A silence never changes the
// instance state; it only stops the notification.
func (e *Evaluator) SetSilenceRepository(repo alert.SilenceRepository) {
	e.silences = repo
}

// EscalationRunner advances pending escalation steps. It is implemented by the
// notification package; the alert package only needs the tick.
type EscalationRunner interface {
	RunDue(ctx context.Context, now time.Time) error
}

// SetEscalationRunner wires the escalation-step runner.
func (e *Evaluator) SetEscalationRunner(runner EscalationRunner) {
	e.escalations = runner
}

// RunEscalations sends any escalation steps whose delay has elapsed.
func (e *Evaluator) RunEscalations(ctx context.Context, now time.Time) error {
	if e.escalations == nil {
		return nil
	}
	return e.escalations.RunDue(ctx, now)
}

// EvaluateAll evaluates every enabled rule and returns the number of state
// transitions that occurred.
func (e *Evaluator) EvaluateAll(ctx context.Context, now time.Time) (int, error) {
	rules, err := e.rules.ListEnabled(ctx)
	if err != nil {
		return 0, err
	}

	transitions := 0
	for _, rule := range rules {
		transitioned, err := e.evaluateRule(ctx, rule, now)
		if err != nil {
			e.logger.Error("alert rule evaluation failed", "rule_id", rule.ID, "org_id", rule.OrgID, "error", err)
			continue
		}
		transitions += transitioned
	}
	metrics.Get().UpdateAlertRules(len(rules))
	return transitions, nil
}

// EvaluateRule evaluates one rule immediately (manual trigger) and returns
// whether a transition occurred.
func (e *Evaluator) EvaluateRule(ctx context.Context, ruleID string, now time.Time) (bool, error) {
	rule, err := e.rules.GetByID(ctx, ruleID)
	if err != nil {
		return false, err
	}
	n, err := e.evaluateRule(ctx, rule, now)
	return n > 0, err
}

// evaluateRule evaluates one rule across every labeled series the metric
// emitted this tick and returns the number of transitions emitted.
func (e *Evaluator) evaluateRule(ctx context.Context, rule *alert.Rule, now time.Time) (int, error) {
	instances, err := e.states.GetByRuleID(ctx, rule.ID)
	if err != nil {
		return 0, err
	}
	if rule.Kind.Effective() == alert.KindSLO {
		return e.evaluateSLORule(ctx, rule, instances, now)
	}

	series, metricErr := e.metrics.SeriesFor(ctx, rule.OrgID, rule.Metric, rule.GroupBy, now)
	if metricErr != nil {
		// The error policy applies to every existing instance; entering the
		// error state notifies once, like a state change.
		for _, inst := range instances {
			transition := e.evaluateInstance(inst, rule, now, nil, true)
			if err := e.states.Upsert(ctx, inst); err != nil {
				return 0, err
			}
			if transition != nil {
				e.emit(ctx, rule, transition)
			}
		}
		metrics.Get().RecordAlertEvaluation(string(alert.StateError))
		return 0, metricErr
	}

	keep := make([]string, 0, len(series))
	transitions := 0
	for _, obs := range series {
		hash := alert.LabelsHash(obs.Labels)
		keep = append(keep, hash)
		inst, ok := instances[hash]
		if !ok {
			inst = alert.NewInstance(rule.ID, obs.Labels)
		}
		transition := e.evaluateInstance(inst, rule, now, obs, false)
		if err := e.states.Upsert(ctx, inst); err != nil {
			return transitions, err
		}
		if transition != nil {
			e.emit(ctx, rule, transition)
			transitions++
		}
	}

	// Drop instances whose label set vanished (device class gone) so state
	// cannot accrue silently.
	if err := e.states.DeleteStaleForRule(ctx, rule.ID, keep); err != nil {
		e.logger.Error("alert stale instance cleanup failed", "rule_id", rule.ID, "error", err)
	}
	return transitions, nil
}

// BurnRate is the observed error rate divided by the allowed error rate.
func BurnRate(sliPercent, target float64) float64 {
	allowed := 100 - target
	if allowed <= 0 {
		return 0
	}
	return (100 - sliPercent) / allowed
}

// evaluateSLORule evaluates the short and long windows and feeds the smaller
// burn rate into the normal state machine, so pending/firing/repeat semantics
// stay identical to threshold rules.
func (e *Evaluator) evaluateSLORule(ctx context.Context, rule *alert.Rule, instances map[string]*alert.Instance, now time.Time) (int, error) {
	inst, ok := instances[""]
	if !ok {
		inst = alert.NewInstance(rule.ID, nil)
	}

	shortPct, shortNoData, err := e.metrics.SLISeries(ctx, rule.OrgID, rule.Metric, int64(rule.SLOShortWindowSeconds), now)
	if err != nil {
		transition := e.evaluateInstance(inst, rule, now, nil, true)
		if upsertErr := e.states.Upsert(ctx, inst); upsertErr != nil {
			return 0, upsertErr
		}
		if transition != nil {
			e.emit(ctx, rule, transition)
		}
		return 0, err
	}
	longPct, longNoData, err := e.metrics.SLISeries(ctx, rule.OrgID, rule.Metric, int64(rule.SLOLongWindowSeconds), now)
	if err != nil {
		transition := e.evaluateInstance(inst, rule, now, nil, true)
		if upsertErr := e.states.Upsert(ctx, inst); upsertErr != nil {
			return 0, upsertErr
		}
		if transition != nil {
			e.emit(ctx, rule, transition)
		}
		return 0, err
	}

	var transition *alert.Transition
	if shortNoData || longNoData {
		transition = inst.EvaluateNoData(rule, now)
	} else {
		value := math.Min(BurnRate(shortPct, rule.SLOTarget), BurnRate(longPct, rule.SLOTarget))
		transition = inst.Evaluate(rule, value, now)
	}
	if transition != nil {
		transition.Reason = describeTransition(rule, transition)
		inst.LastNotifiedAt = now
	}
	if err := e.states.Upsert(ctx, inst); err != nil {
		return 0, err
	}
	if transition != nil {
		e.emit(ctx, rule, transition)
		return 1, nil
	}
	return 0, nil
}

// evaluateInstance advances one instance against its observation and returns
// the notification transition, if any. The attempt is stamped immediately so
// a failing channel re-notifies on the rule's interval, not every tick.
func (e *Evaluator) evaluateInstance(inst *alert.Instance, rule *alert.Rule, now time.Time, obs *LabelSeries, metricFailed bool) *alert.Transition {
	var transition *alert.Transition
	switch {
	case metricFailed:
		transition = inst.EvaluateError(rule, now)
	case obs != nil && obs.NoData:
		transition = inst.EvaluateNoData(rule, now)
	case obs != nil:
		transition = inst.Evaluate(rule, obs.Value, now)
	}
	if transition == nil {
		return nil
	}
	transition.Reason = describeTransition(rule, transition)
	inst.LastNotifiedAt = now
	return transition
}

// describeTransition explains why the state changed, for history and messages.
func describeTransition(rule *alert.Rule, transition *alert.Transition) string {
	switch {
	case transition.To == alert.StateFiring && transition.From == alert.StateFiring:
		return fmt.Sprintf("still firing; re-notified after %ds", rule.NotifyIntervalSeconds)
	case transition.To == alert.StateFiring && transition.From == alert.StatePending:
		return fmt.Sprintf("condition held for %ds", rule.ForSeconds)
	case transition.To == alert.StateFiring:
		return "threshold breached"
	case transition.To == alert.StatePending:
		return fmt.Sprintf("threshold breached; waiting %ds before firing", rule.ForSeconds)
	case transition.To == alert.StateNoData:
		return "metric produced no data"
	case transition.To == alert.StateError:
		return "metric evaluation failed"
	case transition.To == alert.StateInactive && transition.From == alert.StateFiring:
		return "condition cleared"
	case transition.To == alert.StateInactive && transition.From == alert.StatePending:
		return "condition cleared before firing"
	default:
		return "state resolved"
	}
}

// emit persists history and notifies; firing/resolved also annotate and
// invalidate the dashboard cache. Rule labels are merged over the instance's
// fan-out labels so routing and history see one label set.
func (e *Evaluator) emit(ctx context.Context, rule *alert.Rule, transition *alert.Transition) {
	labels := rule.MergedLabels(transition.Labels)
	severity := rule.Severity.Effective()

	e.logger.Info("alert notification",
		"rule_id", rule.ID, "rule", rule.Name, "org_id", rule.OrgID,
		"severity", severity, "labels", labels, "from", transition.From, "to", transition.To,
		"value", transition.Value, "reason", transition.Reason)

	if e.history != nil {
		evt := &alert.Event{
			ID:        uuid.New(),
			RuleID:    rule.ID,
			Labels:    labels,
			Severity:  severity,
			Reason:    transition.Reason,
			FromState: transition.From,
			ToState:   transition.To,
			Value:     transition.Value,
			CreatedAt: transition.At.UnixMilli(),
		}
		if err := e.history.Append(ctx, evt); err != nil {
			e.logger.Error("alert history append failed", "rule_id", rule.ID, "error", err)
		}
	}

	metrics.Get().RecordAlertEvaluation(string(transition.To))
	if e.annotator != nil && (transition.Firing() || transition.Resolved()) {
		if err := e.annotator.Annotate(ctx, rule, transition); err != nil {
			e.logger.Error("alert annotation failed", "rule_id", rule.ID, "error", err)
		}
	}
	if e.dashboardCache != nil && (transition.Firing() || transition.Resolved()) {
		e.dashboardCache.Delete(rule.OrgID)
	}

	// A silence suppresses delivery only; history, annotations and the live
	// stream still record the transition.
	silenced := false
	if e.silences != nil {
		isSilenced, err := e.silences.IsSilenced(ctx, rule.OrgID, rule.ID, alert.LabelsHash(transition.Labels), transition.At)
		if err != nil {
			e.logger.Error("alert silence check failed", "rule_id", rule.ID, "error", err)
		}
		silenced = isSilenced
	}

	// The notifier owns destination selection (contact-point policies); the
	// evaluator must not pre-filter on the legacy webhook URL or a modern rule
	// with no webhook would never reach a contact point.
	if e.notifier != nil && !silenced {
		notif := &alert.Notification{Rule: rule, Transition: transition}
		if err := e.notifier.Notify(ctx, notif); err != nil {
			e.logger.Error("alert notification delivery failed", "rule_id", rule.ID, "error", err)
		}
	}

	payload := map[string]interface{}{
		"ruleId":      rule.ID,
		"ruleName":    rule.Name,
		"metric":      rule.Metric,
		"severity":    severity,
		"labels":      labels,
		"annotations": rule.Annotations,
		"fromState":   transition.From,
		"toState":     transition.To,
		"value":       transition.Value,
		"reason":      transition.Reason,
	}
	if e.publisher != nil {
		e.publisher.Publish("stream/"+rule.OrgID+"/alerts", payload)
	} else if e.hub != nil {
		data, err := json.Marshal(appendOrg(payload, rule.OrgID))
		if err == nil {
			if err := e.hub.BroadcastEvent("alert_notification", data); err != nil {
				e.logger.Error("alert dashboard broadcast failed", "rule_id", rule.ID, "error", err)
			}
		}
	}
	e.publishOrganizationEvent(rule, transition, severity, labels)
}

// publishOrganizationEvent emits the transition on the org-event stream the
// console already subscribes to, so it can invalidate alert queries.
func (e *Evaluator) publishOrganizationEvent(rule *alert.Rule, transition *alert.Transition, severity alert.Severity, labels map[string]string) {
	if e.orgEvents == nil {
		return
	}
	e.orgEvents.PublishOrganizationEvent(rule.OrgID, map[string]interface{}{
		"id":             uuid.New(),
		"type":           "alert",
		"organizationId": rule.OrgID,
		"userId":         "",
		"timestamp":      transition.At.Format(time.RFC3339),
		"data": map[string]interface{}{
			"ruleId":      rule.ID,
			"ruleName":    rule.Name,
			"severity":    severity,
			"labels":      labels,
			"annotations": rule.Annotations,
			"fromState":   transition.From,
			"toState":     transition.To,
			"value":       transition.Value,
			"reason":      transition.Reason,
		},
	})
}

// appendOrg returns a copy of the payload with orgId added for the legacy
// dashboard broadcast, which is not org-scoped by channel.
func appendOrg(payload map[string]interface{}, orgID string) map[string]interface{} {
	out := make(map[string]interface{}, len(payload)+1)
	for key, value := range payload {
		out[key] = value
	}
	out["orgId"] = orgID
	return out
}

// PreviewSeries is one metric series in a dry-run preview.
type PreviewSeries struct {
	Labels   map[string]string
	Value    float64
	Breached bool
	NoData   bool
}

// PreviewResult is a dry-run evaluation of a rule against current metrics.
type PreviewResult struct {
	EvaluatedAt time.Time
	Series      []PreviewSeries
	Err         string
}

// Preview evaluates a rule without touching state, history or notifications.
func (e *Evaluator) Preview(ctx context.Context, rule *alert.Rule, now time.Time) *PreviewResult {
	result := &PreviewResult{EvaluatedAt: now}
	if e.metrics == nil {
		result.Err = "metric source is not available"
		return result
	}
	if rule.Kind.Effective() == alert.KindSLO {
		shortPct, shortNoData, err := e.metrics.SLISeries(ctx, rule.OrgID, rule.Metric, int64(rule.SLOShortWindowSeconds), now)
		if err != nil {
			result.Err = err.Error()
			return result
		}
		longPct, longNoData, err := e.metrics.SLISeries(ctx, rule.OrgID, rule.Metric, int64(rule.SLOLongWindowSeconds), now)
		if err != nil {
			result.Err = err.Error()
			return result
		}
		shortBurn := BurnRate(shortPct, rule.SLOTarget)
		longBurn := BurnRate(longPct, rule.SLOTarget)
		result.Series = append(result.Series,
			PreviewSeries{Labels: map[string]string{"window": "short"}, Value: shortBurn, Breached: rule.Condition.Breached(shortBurn, rule.Threshold), NoData: shortNoData},
			PreviewSeries{Labels: map[string]string{"window": "long"}, Value: longBurn, Breached: rule.Condition.Breached(longBurn, rule.Threshold), NoData: longNoData},
		)
		return result
	}
	series, err := e.metrics.SeriesFor(ctx, rule.OrgID, rule.Metric, rule.GroupBy, now)
	if err != nil {
		result.Err = err.Error()
		return result
	}
	for _, obs := range series {
		result.Series = append(result.Series, PreviewSeries{
			Labels:   obs.Labels,
			Value:    obs.Value,
			Breached: rule.Condition.Breached(obs.Value, rule.Threshold),
			NoData:   obs.NoData,
		})
	}
	return result
}
