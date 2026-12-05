package alert

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/alert"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
)

// recordingNotifier is a test double for the domain Notifier port.
type recordingNotifier struct {
	notifications []*alert.Notification
}

func (n *recordingNotifier) Notify(_ context.Context, notif *alert.Notification) error {
	n.notifications = append(n.notifications, notif)
	return nil
}

// recordingHub records broadcast calls.
type recordingHub struct {
	eventTypes []string
}

func (h *recordingHub) BroadcastEvent(eventType string, _ []byte) error {
	h.eventTypes = append(h.eventTypes, eventType)
	return nil
}

func setupAlertTestDB(t *testing.T) *storage.SQLite {
	t.Helper()
	cfg := storage.DefaultConfig(filepath.Join(t.TempDir(), "alert-app-test.db"))
	s, err := storage.Open(cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func insertDevice(t *testing.T, s *storage.SQLite, id, orgID, deviceClass string, online int) {
	t.Helper()
	now := time.Now().UnixMilli()
	_, err := s.DB().Exec(
		`INSERT INTO devices (id, firebase_install_id, device_class, online, registered_at, last_seen, created_at, updated_at, organization_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, "fcm-"+id, deviceClass, online, now, now, now, now, orgID,
	)
	if err != nil {
		t.Fatalf("insert device %s: %v", id, err)
	}
}

func insertCommand(t *testing.T, s *storage.SQLite, id, deviceID, status string, createdAt time.Time) {
	t.Helper()
	_, err := s.DB().Exec(
		`INSERT INTO commands (id, dispatch_id, device_id, command, created_at, updated_at, status) VALUES (?, ?, ?, 'reboot', ?, ?, ?)`,
		id, "dispatch-"+id, deviceID, createdAt.UnixMilli(), createdAt.UnixMilli(), status,
	)
	if err != nil {
		t.Fatalf("insert command %s: %v", id, err)
	}
}

func aggregateInstance(t *testing.T, states *storage.AlertStateRepository, ctx context.Context, ruleID string, hash string) *alert.Instance {
	instances, err := states.GetByRuleID(ctx, ruleID)
	if err != nil {
		t.Fatalf("GetByRuleID: %v", err)
	}
	inst, ok := instances[hash]
	if !ok {
		t.Fatalf("expected instance for hash %q, got %+v", hash, instances)
	}
	return inst
}

func TestService_CRUDAndScoping(t *testing.T) {
	s := setupAlertTestDB(t)
	service := NewService(
		storage.NewAlertRuleRepository(s.DB()),
		storage.NewAlertStateRepository(s.DB()),
		storage.NewAlertHistoryRepository(s.DB()),
	)
	ctx := context.Background()

	in := &RuleInput{
		OrgID:      "org-1",
		Name:       "offline devices",
		Metric:     alert.MetricDeviceOfflineCount,
		Condition:  alert.ConditionGt,
		Threshold:  1,
		ForSeconds: 0,
		OnNoData:   alert.NoDataNoData,
		OnError:    alert.ErrorResolve,
		Enabled:    true,
	}
	rule, err := service.CreateRule(ctx, in)
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}
	if rule.ID == "" {
		t.Fatal("expected generated rule ID")
	}
	if rule.OnNoData != alert.NoDataNoData || rule.OnError != alert.ErrorResolve {
		t.Errorf("policies not carried: %+v", rule)
	}

	// Invalid input rejected.
	bad := &RuleInput{OrgID: "org-1", Name: "", Metric: alert.MetricDeviceOfflineCount, Condition: alert.ConditionGt}
	if _, err := service.CreateRule(ctx, bad); err == nil {
		t.Error("expected validation error for empty name")
	}

	// Cross-org reads are hidden.
	if _, err := service.GetRule(ctx, "org-2", rule.ID); err != ErrRuleNotFound {
		t.Errorf("cross-org GetRule: %v", err)
	}

	// Update + disable clears the instances.
	in.Enabled = false
	in.Name = "renamed"
	if _, err := service.UpdateRule(ctx, "org-1", rule.ID, in); err != nil {
		t.Fatalf("UpdateRule: %v", err)
	}

	views, err := service.ListRules(ctx, "org-1")
	if err != nil {
		t.Fatalf("ListRules: %v", err)
	}
	if len(views) != 1 || views[0].Rule.Name != "renamed" {
		t.Errorf("ListRules mismatch: %+v", views)
	}

	if err := service.DeleteRule(ctx, "org-1", rule.ID); err != nil {
		t.Fatalf("DeleteRule: %v", err)
	}
	if err := service.DeleteRule(ctx, "org-1", rule.ID); err != ErrRuleNotFound {
		t.Errorf("second delete: %v", err)
	}
}

func TestEvaluator_FiresOnOfflineCount(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	ctx := context.Background()

	insertDevice(t, s, "dev-1", "org-1", "tablet", 0)
	insertDevice(t, s, "dev-2", "org-1", "tablet", 0)
	insertDevice(t, s, "dev-3", "org-1", "phone", 1)

	rule := &alert.Rule{
		ID:         "rule-1",
		OrgID:      "org-1",
		Name:       "offline devices",
		Metric:     alert.MetricDeviceOfflineCount,
		Condition:  alert.ConditionGt,
		Threshold:  1,
		Enabled:    true,
		WebhookURL: "https://hooks.example.com/x",
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save: %v", err)
	}

	notifier := &recordingNotifier{}
	hub := &recordingHub{}
	evaluator := NewEvaluator(rules, states, storage.NewAlertHistoryRepository(s.DB()), NewMetricSource(s.DB(), 0), notifier, hub, nil)

	// Two breaching series: tablet (2 offline) + estate aggregate (2 offline).
	transitions, err := evaluator.EvaluateAll(ctx, time.Now())
	if err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	if transitions != 2 {
		t.Errorf("transitions = %d, want 2 (tablet + aggregate)", transitions)
	}
	if len(notifier.notifications) != 2 {
		t.Fatalf("expected two firing notifications, got %d", len(notifier.notifications))
	}

	inst := aggregateInstance(t, states, ctx, rule.ID, "")
	if inst.State != alert.StateFiring {
		t.Errorf("aggregate state = %s, want firing", inst.State)
	}

	// Devices recover: both series resolve.
	if _, err := s.DB().Exec(`UPDATE devices SET online = 1`); err != nil {
		t.Fatalf("update devices: %v", err)
	}
	if _, err := evaluator.EvaluateAll(ctx, time.Now()); err != nil {
		t.Fatalf("EvaluateAll resolve: %v", err)
	}
	inst = aggregateInstance(t, states, ctx, rule.ID, "")
	if inst.State != alert.StateInactive {
		t.Errorf("aggregate state = %s, want inactive", inst.State)
	}
	if len(notifier.notifications) != 4 {
		t.Errorf("expected firing+resolved notifications per series, got %d", len(notifier.notifications))
	}
}

func TestEvaluator_CommandFailureRatePercent(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	ctx := context.Background()

	insertDevice(t, s, "dev-1", "org-1", "tablet", 1)
	now := time.Now()
	insertCommand(t, s, "cmd-1", "dev-1", "completed", now.Add(-time.Minute))
	insertCommand(t, s, "cmd-2", "dev-1", "failed", now.Add(-time.Minute))
	insertCommand(t, s, "cmd-3", "dev-1", "failed", now.Add(-time.Minute))
	insertCommand(t, s, "cmd-4", "dev-1", "completed", now.Add(-time.Minute))

	rule := &alert.Rule{
		ID:        "rule-1",
		OrgID:     "org-1",
		Name:      "failure rate",
		Metric:    alert.MetricCommandFailureRate,
		Condition: alert.ConditionGte,
		Threshold: 50,
		Enabled:   true,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save: %v", err)
	}

	notifier := &recordingNotifier{}
	hub := &recordingHub{}
	evaluator := NewEvaluator(rules, states, storage.NewAlertHistoryRepository(s.DB()), NewMetricSource(s.DB(), 0), notifier, hub, nil)
	if _, err := evaluator.EvaluateAll(ctx, now); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	inst := aggregateInstance(t, states, ctx, rule.ID, "")
	if inst.State != alert.StateFiring || inst.LastValue != 50 {
		t.Errorf("state = %s value = %v, want firing at 50", inst.State, inst.LastValue)
	}

	if len(hub.eventTypes) != 1 || hub.eventTypes[0] != "alert_notification" {
		t.Errorf("expected one hub broadcast, got %+v", hub.eventTypes)
	}

	// Strictly greater than 50 does not breach.
	rule.Condition = alert.ConditionGt
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := evaluator.EvaluateAll(ctx, now); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	inst = aggregateInstance(t, states, ctx, rule.ID, "")
	if inst.State != alert.StateInactive {
		t.Errorf("state = %s, want inactive after condition change", inst.State)
	}
}

func TestEvaluator_PendingHoldsUntilForDuration(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	ctx := context.Background()

	insertDevice(t, s, "dev-1", "org-1", "tablet", 0)

	rule := &alert.Rule{
		ID:         "rule-1",
		OrgID:      "org-1",
		Name:       "offline pending",
		Metric:     alert.MetricDeviceOfflineCount,
		Condition:  alert.ConditionGt,
		Threshold:  0,
		ForSeconds: 60,
		Enabled:    true,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save: %v", err)
	}

	evaluator := NewEvaluator(rules, states, nil, NewMetricSource(s.DB(), 0), nil, nil, nil)
	t0 := time.Now()

	if _, err := evaluator.EvaluateAll(ctx, t0); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	inst := aggregateInstance(t, states, ctx, rule.ID, "")
	if inst.State != alert.StatePending {
		t.Errorf("state = %s, want pending during For window", inst.State)
	}

	if _, err := evaluator.EvaluateAll(ctx, t0.Add(90*time.Second)); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	inst = aggregateInstance(t, states, ctx, rule.ID, "")
	if inst.State != alert.StateFiring {
		t.Errorf("state = %s, want firing after For elapsed", inst.State)
	}
}

func TestMetricSource_LabelFanOut(t *testing.T) {
	s := setupAlertTestDB(t)
	ctx := context.Background()

	insertDevice(t, s, "dev-1", "org-1", "tablet", 0)
	insertDevice(t, s, "dev-2", "org-1", "tablet", 1)
	insertDevice(t, s, "dev-3", "org-1", "phone", 1)
	insertDevice(t, s, "dev-4", "org-1", "phone", 1)

	source := NewMetricSource(s.DB(), 0)
	series, err := source.Series(ctx, "org-1", alert.MetricDeviceOfflinePercent, time.Now())
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	if len(series) != 3 {
		t.Fatalf("expected 2 class series + aggregate, got %d", len(series))
	}
	byClass := make(map[string]float64)
	var aggregate *LabelSeries
	for _, obs := range series {
		if obs.Labels == nil {
			aggregate = obs
			continue
		}
		byClass[obs.Labels["device_class"]] = obs.Value
	}
	if aggregate == nil || aggregate.Value != 25 {
		t.Errorf("aggregate offline percent = %v, want 25", series)
	}
	if byClass["tablet"] != 50 || byClass["phone"] != 0 {
		t.Errorf("class breakdown wrong: %+v", byClass)
	}

	// Empty estate: percent reports no data.
	series, err = source.Series(ctx, "org-empty", alert.MetricDeviceOfflinePercent, time.Now())
	if err != nil {
		t.Fatalf("Series empty: %v", err)
	}
	if len(series) != 1 || !series[0].NoData {
		t.Errorf("empty estate should report no-data, got %+v", series)
	}
}

func TestMetricSource_NoDataFailureRate(t *testing.T) {
	s := setupAlertTestDB(t)
	ctx := context.Background()

	insertDevice(t, s, "dev-1", "org-1", "tablet", 1)

	source := NewMetricSource(s.DB(), 0)
	series, err := source.Series(ctx, "org-1", alert.MetricCommandFailureRate, time.Now())
	if err != nil {
		t.Fatalf("Series: %v", err)
	}
	if len(series) != 1 || !series[0].NoData {
		t.Errorf("zero-command window should flag no-data: %+v", series)
	}
}

func TestEvaluator_NoDataPolicyBridges(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	ctx := context.Background()

	insertDevice(t, s, "dev-1", "org-1", "tablet", 1)

	rule := &alert.Rule{
		ID:         "rule-1",
		OrgID:      "org-1",
		Name:       "failure rate on no-data",
		Metric:     alert.MetricCommandFailureRate,
		Condition:  alert.ConditionGte,
		Threshold:  50,
		Enabled:    true,
		OnNoData:   alert.NoDataNoData,
		WebhookURL: "https://hooks.example.com/x",
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save: %v", err)
	}

	notifier := &recordingNotifier{}
	evaluator := NewEvaluator(rules, states, nil, NewMetricSource(s.DB(), 0), notifier, nil, nil)
	if _, err := evaluator.EvaluateAll(ctx, time.Now()); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	inst := aggregateInstance(t, states, ctx, rule.ID, "")
	if inst.State != alert.StateNoData {
		t.Errorf("state = %s, want no_data with on_no_data policy", inst.State)
	}
	if len(notifier.notifications) != 1 {
		t.Errorf("expected no-data entry notification, got %d", len(notifier.notifications))
	}

	// A rule resolving on no-data recovers a firing instance.
	ruleMapping := &alert.Rule{
		ID:         "rule-2",
		OrgID:      "org-1",
		Name:       "failure rate resolve on no-data",
		Metric:     alert.MetricCommandFailureRate,
		Condition:  alert.ConditionGte,
		Threshold:  50,
		Enabled:    true,
		OnNoData:   alert.NoDataResolve,
		WebhookURL: "https://hooks.example.com/x",
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
	if err := rules.Save(ctx, ruleMapping); err != nil {
		t.Fatalf("Save second: %v", err)
	}
	now := time.Now()
	insertCommand(t, s, "cmd-1", "dev-1", "failed", now.Add(-time.Minute))
	if _, err := evaluator.EvaluateAll(ctx, now); err != nil {
		t.Fatalf("EvaluateAll second: %v", err)
	}
	inst = aggregateInstance(t, states, ctx, ruleMapping.ID, "")
	if inst.State != alert.StateFiring {
		t.Fatalf("expected firing with commands present, got %s", inst.State)
	}
	// Window expires without new commands: no-data resolve heals.
	if _, err := s.DB().Exec(`DELETE FROM commands`); err != nil {
		t.Fatalf("prune commands: %v", err)
	}
	if _, err := evaluator.EvaluateAll(ctx, now); err != nil {
		t.Fatalf("EvaluateAll no-data: %v", err)
	}
	inst = aggregateInstance(t, states, ctx, ruleMapping.ID, "")
	if inst.State != alert.StateInactive {
		t.Errorf("state = %s, want resolved on no-data policy", inst.State)
	}
}

func TestHistory_AppendAndQuery(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	history := storage.NewAlertHistoryRepository(s.DB())
	ctx := context.Background()

	insertDevice(t, s, "dev-1", "org-1", "tablet", 0)

	rule := &alert.Rule{
		ID:        "rule-1",
		OrgID:     "org-1",
		Name:      "history rule",
		Metric:    alert.MetricDeviceOfflineCount,
		Condition: alert.ConditionGt,
		Threshold: 0,
		Enabled:   true,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save: %v", err)
	}

	evaluator := NewEvaluator(rules, states, history, NewMetricSource(s.DB(), 0), nil, nil, nil)
	if _, err := evaluator.EvaluateAll(ctx, time.Now()); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}

	events, err := history.ListByOrg(ctx, "org-1", "", 10)
	if err != nil {
		t.Fatalf("ListByOrg: %v", err)
	}
	// Class series + aggregate both fired.
	if len(events) != 2 {
		t.Fatalf("expected class+aggregate events, got %d", len(events))
	}
	if events[0].FromState != alert.StateInactive || events[0].ToState != alert.StateFiring {
		t.Errorf("event states wrong: %+v", events[0])
	}

	if _, err := s.DB().Exec(`UPDATE devices SET online = 1`); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := evaluator.EvaluateAll(ctx, time.Now()); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	events, _ = history.ListByOrg(ctx, "org-1", "", 10)
	if len(events) != 4 {
		t.Errorf("expected firing+resolved for both series, got %d", len(events))
	}
}

func TestEvaluator_RepeatNotifications(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	ctx := context.Background()

	insertDevice(t, s, "dev-1", "org-1", "tablet", 0)

	rule := &alert.Rule{
		ID:                    "rule-1",
		OrgID:                 "org-1",
		Name:                  "repeat notify",
		Metric:                alert.MetricDeviceOfflineCount,
		Condition:             alert.ConditionGt,
		Threshold:             0,
		NotifyIntervalSeconds: 60,
		Enabled:               true,
		WebhookURL:            "https://hooks.example.com/x",
		CreatedAt:             time.Now(),
		UpdatedAt:             time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save: %v", err)
	}

	notifier := &recordingNotifier{}
	evaluator := NewEvaluator(rules, states, nil, NewMetricSource(s.DB(), 0), notifier, nil, nil)
	t0 := time.Now()

	if _, err := evaluator.EvaluateAll(ctx, t0); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	if len(notifier.notifications) != 2 {
		t.Fatalf("expected firing notifications (class+aggregate), got %d", len(notifier.notifications))
	}

	// Within re-notify window: no new notification.
	if _, err := evaluator.EvaluateAll(ctx, t0.Add(30*time.Second)); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	if len(notifier.notifications) != 2 {
		t.Errorf("window should suppress, got %d notifications", len(notifier.notifications))
	}

	// Past interval: fires again per series.
	if _, err := evaluator.EvaluateAll(ctx, t0.Add(61*time.Second)); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	if len(notifier.notifications) != 4 {
		t.Errorf("expected re-notification per series, got %d", len(notifier.notifications))
	}

	// Resolves once, firing stops re-notifying.
	if _, err := s.DB().Exec(`UPDATE devices SET online = 1`); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := evaluator.EvaluateAll(ctx, t0.Add(2*time.Minute)); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	last := notifier.notifications[len(notifier.notifications)-1]
	if !last.Transition.Resolved() {
		t.Errorf("expected resolved notify as last event, got %d events", len(notifier.notifications))
	}
}

func TestService_PersistsRoutingMetadata(t *testing.T) {
	s := setupAlertTestDB(t)
	service := NewService(
		storage.NewAlertRuleRepository(s.DB()),
		storage.NewAlertStateRepository(s.DB()),
		storage.NewAlertHistoryRepository(s.DB()),
	)
	ctx := context.Background()

	rule, err := service.CreateRule(ctx, &RuleInput{
		OrgID:       "org-1",
		Name:        "cpu critical",
		Metric:      alert.MetricDeviceCPUPercent,
		Condition:   alert.ConditionGt,
		Threshold:   90,
		Severity:    alert.SeverityCritical,
		Labels:      map[string]string{"team": "platform"},
		Annotations: map[string]string{"runbook": "https://runbooks/cpu"},
		Enabled:     true,
	})
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}

	view, err := service.GetRule(ctx, "org-1", rule.ID)
	if err != nil {
		t.Fatalf("GetRule: %v", err)
	}
	if view.Rule.Severity != alert.SeverityCritical {
		t.Errorf("severity = %q, want critical", view.Rule.Severity)
	}
	if view.Rule.Labels["team"] != "platform" {
		t.Errorf("labels = %+v, want team=platform", view.Rule.Labels)
	}
	if view.Rule.Annotations["runbook"] != "https://runbooks/cpu" {
		t.Errorf("annotations = %+v, want the runbook", view.Rule.Annotations)
	}
}

func TestEvaluatorHistoryCarriesRoutingContext(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	history := storage.NewAlertHistoryRepository(s.DB())
	ctx := context.Background()

	insertDevice(t, s, "device-1", "org-1", "tablet", 0)

	rule := &alert.Rule{
		ID:        "rule-1",
		OrgID:     "org-1",
		Name:      "offline tablet",
		Metric:    alert.MetricDeviceOfflineCount,
		Condition: alert.ConditionGt,
		Threshold: 0,
		Severity:  alert.SeverityCritical,
		Labels:    map[string]string{"team": "platform"},
		Enabled:   true,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save rule: %v", err)
	}

	evaluator := NewEvaluator(rules, states, history, NewMetricSource(s.DB(), 0), nil, nil, nil)
	if _, err := evaluator.EvaluateAll(ctx, time.Now()); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}

	events, err := history.ListByOrg(ctx, "org-1", "rule-1", 10)
	if err != nil {
		t.Fatalf("ListByOrg: %v", err)
	}
	if len(events) == 0 {
		t.Fatal("expected a firing history event")
	}
	for _, evt := range events {
		if evt.Severity != alert.SeverityCritical {
			t.Errorf("event severity = %q, want critical", evt.Severity)
		}
		if evt.RuleName != "offline tablet" {
			t.Errorf("event rule name = %q, want the joined name", evt.RuleName)
		}
		if evt.Reason == "" {
			t.Error("event reason is empty")
		}
		if evt.Labels["team"] != "platform" {
			t.Errorf("event labels = %+v, want the rule label merged in", evt.Labels)
		}
	}
}

type stubRulePolicyRefs struct {
	count int
}

func (s stubRulePolicyRefs) CountPoliciesReferencingRule(context.Context, string, string) (int, error) {
	return s.count, nil
}

func TestService_DeleteRuleBlockedWhileReferenced(t *testing.T) {
	s := setupAlertTestDB(t)
	service := NewService(
		storage.NewAlertRuleRepository(s.DB()),
		storage.NewAlertStateRepository(s.DB()),
		storage.NewAlertHistoryRepository(s.DB()),
	)
	service.SetPolicyReferenceChecker(stubRulePolicyRefs{count: 1})
	ctx := context.Background()

	rule, err := service.CreateRule(ctx, &RuleInput{
		OrgID:     "org-1",
		Name:      "referenced",
		Metric:    alert.MetricDeviceOfflineCount,
		Condition: alert.ConditionGt,
		Threshold: 0,
		Enabled:   true,
	})
	if err != nil {
		t.Fatalf("CreateRule: %v", err)
	}
	if err := service.DeleteRule(ctx, "org-1", rule.ID); err != ErrRuleInUse {
		t.Fatalf("DeleteRule error = %v, want ErrRuleInUse", err)
	}
}

func TestMetricSource_GroupBySelectors(t *testing.T) {
	s := setupAlertTestDB(t)
	insertDevice(t, s, "dev-1", "org-1", "tablet", 0)
	insertDevice(t, s, "dev-2", "org-1", "phone", 1)
	source := NewMetricSource(s.DB(), 0)
	ctx := context.Background()
	now := time.Now()

	estate, err := source.SeriesFor(ctx, "org-1", alert.MetricDeviceOfflineCount, alert.GroupByEstate, now)
	if err != nil {
		t.Fatalf("estate: %v", err)
	}
	if len(estate) != 1 || len(estate[0].Labels) != 0 {
		t.Fatalf("estate series = %+v, want one unlabeled aggregate", estate)
	}

	classes, err := source.SeriesFor(ctx, "org-1", alert.MetricDeviceOfflineCount, alert.GroupByDeviceClass, now)
	if err != nil {
		t.Fatalf("device_class: %v", err)
	}
	if len(classes) != 2 {
		t.Fatalf("device_class series = %+v, want two classes", classes)
	}
	for _, item := range classes {
		if item.Labels["device_class"] == "" || item.Labels["device_id"] != "" {
			t.Fatalf("device_class labels = %+v, want only device_class", item.Labels)
		}
	}

	devices, err := source.SeriesFor(ctx, "org-1", alert.MetricDeviceOfflineCount, alert.GroupByDeviceID, now)
	if err != nil {
		t.Fatalf("device_id: %v", err)
	}
	if len(devices) != 2 {
		t.Fatalf("device_id series = %+v, want two devices", devices)
	}
	for _, item := range devices {
		if item.Labels["device_id"] == "" {
			t.Fatalf("device_id labels = %+v, want a device_id", item.Labels)
		}
	}
}

type recordingOrgEvents struct {
	events []map[string]interface{}
}

func (r *recordingOrgEvents) PublishOrganizationEvent(_ string, data interface{}) {
	if event, ok := data.(map[string]interface{}); ok {
		r.events = append(r.events, event)
	}
}

func TestEvaluatorPublishesOrganizationAlertEvent(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	ctx := context.Background()
	insertDevice(t, s, "device-1", "org-1", "tablet", 0)

	rule := &alert.Rule{
		ID: "rule-1", OrgID: "org-1", Name: "offline",
		Metric: alert.MetricDeviceOfflineCount, Condition: alert.ConditionGt,
		Threshold: 0, Enabled: true, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save rule: %v", err)
	}

	events := &recordingOrgEvents{}
	evaluator := NewEvaluator(rules, states, storage.NewAlertHistoryRepository(s.DB()), NewMetricSource(s.DB(), 0), nil, nil, nil)
	evaluator.SetOrganizationEventPublisher(events)
	if _, err := evaluator.EvaluateAll(ctx, time.Now()); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	if len(events.events) == 0 {
		t.Fatal("expected at least one organization alert event")
	}
	if events.events[0]["type"] != "alert" {
		t.Fatalf("event type = %v, want alert", events.events[0]["type"])
	}
}

func TestSilenceSuppressesDeliveryButKeepsHistory(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	history := storage.NewAlertHistoryRepository(s.DB())
	silences := storage.NewSilenceRepository(s.DB())
	ctx := context.Background()

	insertDevice(t, s, "device-1", "org-1", "tablet", 0)
	rule := &alert.Rule{
		ID: "rule-1", OrgID: "org-1", Name: "offline",
		Metric: alert.MetricDeviceOfflineCount, Condition: alert.ConditionGt,
		Threshold: 0, Enabled: true, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save rule: %v", err)
	}
	now := time.Now()
	if err := silences.Save(ctx, &alert.Silence{
		ID: "silence-1", OrgID: "org-1", RuleID: rule.ID,
		Reason: "maintenance", CreatedBy: "user-1",
		StartsAt: now.Add(-time.Minute), EndsAt: now.Add(time.Hour), CreatedAt: now,
	}); err != nil {
		t.Fatalf("Save silence: %v", err)
	}

	notifier := &recordingNotifier{}
	evaluator := NewEvaluator(rules, states, history, NewMetricSource(s.DB(), 0), notifier, nil, nil)
	evaluator.SetSilenceRepository(silences)
	if _, err := evaluator.EvaluateAll(ctx, now); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	if len(notifier.notifications) != 0 {
		t.Fatalf("silenced transitions notified %d times, want 0", len(notifier.notifications))
	}
	events, err := history.ListByOrg(ctx, "org-1", rule.ID, 10)
	if err != nil {
		t.Fatalf("ListByOrg: %v", err)
	}
	if len(events) == 0 {
		t.Fatal("silence must not suppress history")
	}
}

func TestService_ListInstancesSummaryAndAcknowledge(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	history := storage.NewAlertHistoryRepository(s.DB())
	silences := storage.NewSilenceRepository(s.DB())
	service := NewService(rules, states, history)
	service.SetSilenceRepository(silences)
	ctx := context.Background()

	insertDevice(t, s, "device-1", "org-1", "tablet", 0)
	rule := &alert.Rule{
		ID: "rule-1", OrgID: "org-1", Name: "offline",
		Metric: alert.MetricDeviceOfflineCount, Condition: alert.ConditionGt,
		Threshold: 0, Severity: alert.SeverityCritical, Enabled: true,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save rule: %v", err)
	}
	evaluator := NewEvaluator(rules, states, history, NewMetricSource(s.DB(), 0), nil, nil, nil)
	if _, err := evaluator.EvaluateAll(ctx, time.Now()); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}

	entries, err := service.ListInstances(ctx, "org-1", InstanceFilter{State: "firing"})
	if err != nil {
		t.Fatalf("ListInstances: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("expected firing instances")
	}
	if entries[0].Severity != alert.SeverityCritical || entries[0].RuleName != "offline" {
		t.Fatalf("entry = %+v, want severity/rule name", entries[0])
	}

	summary, err := service.Summary(ctx, "org-1")
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if summary.Firing == 0 || summary.RulesEnabled != 1 {
		t.Fatalf("summary = %+v, want firing instances and one enabled rule", summary)
	}

	if err := service.AcknowledgeInstance(ctx, "org-1", entries[0].ID, "user-1"); err != nil {
		t.Fatalf("AcknowledgeInstance: %v", err)
	}
	entries, err = service.ListInstances(ctx, "org-1", InstanceFilter{State: "firing"})
	if err != nil {
		t.Fatalf("ListInstances after ack: %v", err)
	}
	if len(entries) == 0 || entries[0].AcknowledgedBy != "user-1" || entries[0].AcknowledgedAt.IsZero() {
		t.Fatalf("ack not reflected: %+v", entries)
	}
}

func TestService_SilenceLifecycle(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	history := storage.NewAlertHistoryRepository(s.DB())
	silences := storage.NewSilenceRepository(s.DB())
	service := NewService(rules, states, history)
	service.SetSilenceRepository(silences)
	ctx := context.Background()

	rule := &alert.Rule{
		ID: "rule-1", OrgID: "org-1", Name: "offline",
		Metric: alert.MetricDeviceOfflineCount, Condition: alert.ConditionGt,
		Threshold: 0, Enabled: true, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save rule: %v", err)
	}

	silence, err := service.CreateSilence(ctx, "org-1", &SilenceInput{
		RuleID: rule.ID, Reason: "maintenance", CreatedBy: "user-1",
		EndsAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateSilence: %v", err)
	}
	active, err := service.ListSilences(ctx, "org-1")
	if err != nil || len(active) != 1 {
		t.Fatalf("ListSilences = %v err=%v, want one", active, err)
	}
	if err := service.DeleteSilence(ctx, "org-1", silence.ID); err != nil {
		t.Fatalf("DeleteSilence: %v", err)
	}
	active, err = service.ListSilences(ctx, "org-1")
	if err != nil || len(active) != 0 {
		t.Fatalf("ListSilences after delete = %v err=%v, want none", active, err)
	}
}

func TestService_AssignInstance(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	history := storage.NewAlertHistoryRepository(s.DB())
	service := NewService(rules, states, history)
	ctx := context.Background()

	insertDevice(t, s, "device-1", "org-1", "tablet", 0)
	rule := &alert.Rule{
		ID: "rule-1", OrgID: "org-1", Name: "offline",
		Metric: alert.MetricDeviceOfflineCount, Condition: alert.ConditionGt,
		Threshold: 0, Enabled: true, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save rule: %v", err)
	}
	evaluator := NewEvaluator(rules, states, history, NewMetricSource(s.DB(), 0), nil, nil, nil)
	if _, err := evaluator.EvaluateAll(ctx, time.Now()); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}

	entries, err := service.ListInstances(ctx, "org-1", InstanceFilter{})
	if err != nil || len(entries) == 0 {
		t.Fatalf("ListInstances = %v err=%v", entries, err)
	}
	if err := service.AssignInstance(ctx, "org-1", entries[0].ID, "user-2"); err != nil {
		t.Fatalf("AssignInstance: %v", err)
	}
	entries, err = service.ListInstances(ctx, "org-1", InstanceFilter{})
	if err != nil {
		t.Fatalf("ListInstances after assign: %v", err)
	}
	if entries[0].AssignedTo != "user-2" || entries[0].AssignedAt.IsZero() {
		t.Fatalf("assignment not reflected: %+v", entries[0])
	}
	if err := service.AssignInstance(ctx, "org-1", entries[0].ID, ""); err != nil {
		t.Fatalf("Unassign: %v", err)
	}
	entries, err = service.ListInstances(ctx, "org-1", InstanceFilter{})
	if err != nil {
		t.Fatalf("ListInstances after unassign: %v", err)
	}
	if entries[0].AssignedTo != "" {
		t.Fatalf("assignment not cleared: %+v", entries[0])
	}
}

func TestService_HistoryFiltersAndPagination(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	history := storage.NewAlertHistoryRepository(s.DB())
	service := NewService(rules, states, history)
	ctx := context.Background()

	rule := &alert.Rule{
		ID: "rule-1", OrgID: "org-1", Name: "offline",
		Metric: alert.MetricDeviceOfflineCount, Condition: alert.ConditionGt,
		Threshold: 0, Enabled: true, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save rule: %v", err)
	}
	base := time.Now().Add(-2 * time.Hour).UnixMilli()
	for _, evt := range []*alert.Event{
		{ID: "e1", RuleID: rule.ID, FromState: alert.StateInactive, ToState: alert.StateFiring, Value: 1, CreatedAt: base},
		{ID: "e2", RuleID: rule.ID, FromState: alert.StateFiring, ToState: alert.StateInactive, Value: 0, CreatedAt: base + 3_600_000},
	} {
		if err := history.Append(ctx, evt); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}

	events, total, err := service.HistoryFiltered(ctx, "org-1", alert.HistoryFilter{ToState: alert.StateFiring, Limit: 10})
	if err != nil || total != 1 || len(events) != 1 {
		t.Fatalf("to_state filter = %v total=%d err=%v, want one firing event", events, total, err)
	}

	events, total, err = service.HistoryFiltered(ctx, "org-1", alert.HistoryFilter{Limit: 1, Offset: 1})
	if err != nil || total != 2 || len(events) != 1 {
		t.Fatalf("pagination = %v total=%d err=%v, want one event of two", events, total, err)
	}

	events, total, err = service.HistoryFiltered(ctx, "org-1", alert.HistoryFilter{Start: base + 1_800_000, Limit: 10})
	if err != nil || total != 1 || len(events) != 1 || events[0].ID != "e2" {
		t.Fatalf("start filter = %v total=%d err=%v, want e2", events, total, err)
	}
}

func TestEvaluator_PreviewDoesNotPersist(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	ctx := context.Background()
	insertDevice(t, s, "device-1", "org-1", "tablet", 0)

	rule := &alert.Rule{
		ID: "rule-1", OrgID: "org-1", Name: "offline",
		Metric: alert.MetricDeviceOfflineCount, Condition: alert.ConditionGt,
		Threshold: 0, Enabled: true, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	evaluator := NewEvaluator(rules, states, nil, NewMetricSource(s.DB(), 0), nil, nil, nil)
	result := evaluator.Preview(ctx, rule, time.Now())
	if result.Err != "" {
		t.Fatalf("Preview error: %s", result.Err)
	}
	if len(result.Series) == 0 {
		t.Fatal("expected preview series")
	}
	breached := false
	for _, series := range result.Series {
		if series.Breached {
			breached = true
		}
	}
	if !breached {
		t.Fatal("expected at least one breached series")
	}
	instances, err := states.ListByOrg(ctx, "org-1")
	if err != nil {
		t.Fatalf("ListByOrg: %v", err)
	}
	if len(instances) != 0 {
		t.Fatalf("preview persisted instances: %+v", instances)
	}
}

func TestService_ListSilencesIncludesUpcoming(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	history := storage.NewAlertHistoryRepository(s.DB())
	silences := storage.NewSilenceRepository(s.DB())
	service := NewService(rules, states, history)
	service.SetSilenceRepository(silences)
	ctx := context.Background()

	rule := &alert.Rule{
		ID: "rule-1", OrgID: "org-1", Name: "offline",
		Metric: alert.MetricDeviceOfflineCount, Condition: alert.ConditionGt,
		Threshold: 0, Enabled: true, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save rule: %v", err)
	}
	now := time.Now()
	if err := silences.Save(ctx, &alert.Silence{
		ID: "window-1", OrgID: "org-1", RuleID: rule.ID,
		Reason: "maintenance", CreatedBy: "user-1",
		StartsAt: now.Add(time.Hour), EndsAt: now.Add(2 * time.Hour), CreatedAt: now,
	}); err != nil {
		t.Fatalf("Save silence: %v", err)
	}
	listed, err := service.ListSilences(ctx, "org-1")
	if err != nil || len(listed) != 1 {
		t.Fatalf("ListSilences = %v err=%v, want the upcoming window", listed, err)
	}
	active, err := silences.IsSilenced(ctx, "org-1", rule.ID, "", now)
	if err != nil || active {
		t.Fatalf("IsSilenced now = %v err=%v, want false before the window", active, err)
	}
	during, err := silences.IsSilenced(ctx, "org-1", rule.ID, "", now.Add(90*time.Minute))
	if err != nil || !during {
		t.Fatalf("IsSilenced during = %v err=%v, want true", during, err)
	}
}

func TestRule_ValidateWebhookURL(t *testing.T) {
	base := alert.Rule{
		OrgID: "org-1", Name: "offline", Metric: alert.MetricDeviceOfflineCount,
		Condition: alert.ConditionGt, Threshold: 0, Severity: alert.SeverityWarning,
	}
	invalid := base
	invalid.WebhookURL = "ftp://example.com/hook"
	if err := invalid.Validate(); err == nil {
		t.Fatal("expected an invalid webhook URL to be rejected")
	}
	valid := base
	valid.WebhookURL = "https://example.com/hook"
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid webhook URL rejected: %v", err)
	}
}

func TestService_ListInstancesDeviceID(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	history := storage.NewAlertHistoryRepository(s.DB())
	service := NewService(rules, states, history)
	ctx := context.Background()
	insertDevice(t, s, "device-1", "org-1", "tablet", 0)

	rule := &alert.Rule{
		ID: "rule-1", OrgID: "org-1", Name: "offline",
		Metric: alert.MetricDeviceOfflineCount, Condition: alert.ConditionGt,
		Threshold: 0, GroupBy: alert.GroupByDeviceID, Enabled: true,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save rule: %v", err)
	}
	evaluator := NewEvaluator(rules, states, history, NewMetricSource(s.DB(), 0), nil, nil, nil)
	if _, err := evaluator.EvaluateAll(ctx, time.Now()); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	entries, err := service.ListInstances(ctx, "org-1", InstanceFilter{})
	if err != nil || len(entries) == 0 {
		t.Fatalf("ListInstances = %v err=%v", entries, err)
	}
	if entries[0].DeviceID != "device-1" {
		t.Fatalf("device_id = %q, want device-1", entries[0].DeviceID)
	}
}

func TestMetricSource_SLISeries(t *testing.T) {
	s := setupAlertTestDB(t)
	ctx := context.Background()
	insertDevice(t, s, "device-1", "org-1", "tablet", 1)
	now := time.Now()
	for i := 0; i < 10; i++ {
		status := "success"
		if i == 0 {
			status = "failed"
		}
		insertCommand(t, s, "cmd-"+string(rune('a'+i)), "device-1", status, now.Add(-time.Minute))
	}
	source := NewMetricSource(s.DB(), 0)
	value, noData, err := source.SLISeries(ctx, "org-1", alert.MetricCommandSuccessRate, 3600, now)
	if err != nil || noData {
		t.Fatalf("command success SLI = %v noData=%v err=%v", value, noData, err)
	}
	if value < 89.9 || value > 90.1 {
		t.Fatalf("command success SLI = %v, want 90", value)
	}

	if _, err := s.DB().Exec(`INSERT INTO telemetry (id, device_id, received_at, frame_data) VALUES ('t1', 'device-1', ?, '{}')`, now.UnixMilli()); err != nil {
		t.Fatalf("insert telemetry: %v", err)
	}
	reporting, noData, err := source.SLISeries(ctx, "org-1", alert.MetricDeviceReportingRate, 3600, now)
	if err != nil || noData {
		t.Fatalf("reporting SLI = %v noData=%v err=%v", reporting, noData, err)
	}
	if reporting != 100 {
		t.Fatalf("reporting SLI = %v, want 100", reporting)
	}
}

func TestEvaluator_SLOBurnRate(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	history := storage.NewAlertHistoryRepository(s.DB())
	ctx := context.Background()
	insertDevice(t, s, "device-1", "org-1", "tablet", 1)
	now := time.Now()
	for i := 0; i < 100; i++ {
		status := "success"
		if i < 5 {
			status = "failed"
		}
		insertCommand(t, s, "cmd-"+string(rune('a'+i%26))+"-"+string(rune('a'+i/26)), "device-1", status, now.Add(-time.Minute))
	}
	rule := &alert.Rule{
		ID: "slo-1", OrgID: "org-1", Name: "command success",
		Metric: alert.MetricCommandSuccessRate, Condition: alert.ConditionGt,
		Threshold: 1, Kind: alert.KindSLO, SLOTarget: 99,
		SLOWindowSeconds: 3600, SLOShortWindowSeconds: 300, SLOLongWindowSeconds: 600,
		Enabled: true, CreatedAt: now, UpdatedAt: now,
	}
	if err := rules.Save(ctx, rule); err != nil {
		t.Fatalf("Save rule: %v", err)
	}
	evaluator := NewEvaluator(rules, states, history, NewMetricSource(s.DB(), 0), nil, nil, nil)
	if _, err := evaluator.EvaluateAll(ctx, now); err != nil {
		t.Fatalf("EvaluateAll: %v", err)
	}
	instances, err := states.GetByRuleID(ctx, rule.ID)
	if err != nil {
		t.Fatalf("GetByRuleID: %v", err)
	}
	inst, ok := instances[""]
	if !ok {
		t.Fatalf("SLO instance missing: %+v", instances)
	}
	if inst.State != alert.StateFiring {
		t.Fatalf("state = %s, want firing", inst.State)
	}
	if inst.LastValue < 4.9 || inst.LastValue > 5.1 {
		t.Fatalf("burn rate = %v, want 5", inst.LastValue)
	}
}

func TestRule_ValidateSLO(t *testing.T) {
	base := alert.Rule{
		OrgID: "org-1", Name: "slo", Metric: alert.MetricCommandSuccessRate,
		Condition: alert.ConditionGt, Threshold: 1, Kind: alert.KindSLO,
		SLOTarget: 99, SLOWindowSeconds: 3600, SLOShortWindowSeconds: 300, SLOLongWindowSeconds: 600,
	}
	if err := base.Validate(); err != nil {
		t.Fatalf("valid SLO rejected: %v", err)
	}
	badTarget := base
	badTarget.SLOTarget = 100
	if err := badTarget.Validate(); err == nil {
		t.Fatal("target 100 must be rejected")
	}
	badWindows := base
	badWindows.SLOShortWindowSeconds = 900
	badWindows.SLOLongWindowSeconds = 600
	if err := badWindows.Validate(); err == nil {
		t.Fatal("short > long must be rejected")
	}
}

func TestEvaluator_PreviewSLO(t *testing.T) {
	s := setupAlertTestDB(t)
	rules := storage.NewAlertRuleRepository(s.DB())
	states := storage.NewAlertStateRepository(s.DB())
	ctx := context.Background()
	insertDevice(t, s, "device-1", "org-1", "tablet", 1)
	now := time.Now()
	for i := 0; i < 10; i++ {
		status := "success"
		if i < 2 {
			status = "failed"
		}
		insertCommand(t, s, "cmd-"+string(rune('a'+i)), "device-1", status, now.Add(-time.Minute))
	}
	rule := &alert.Rule{
		ID: "slo-1", OrgID: "org-1", Name: "command success",
		Metric: alert.MetricCommandSuccessRate, Condition: alert.ConditionGt,
		Threshold: 1, Kind: alert.KindSLO, SLOTarget: 99,
		SLOWindowSeconds: 3600, SLOShortWindowSeconds: 300, SLOLongWindowSeconds: 600,
	}
	evaluator := NewEvaluator(rules, states, nil, NewMetricSource(s.DB(), 0), nil, nil, nil)
	result := evaluator.Preview(ctx, rule, now)
	if result.Err != "" {
		t.Fatalf("Preview: %s", result.Err)
	}
	if len(result.Series) != 2 {
		t.Fatalf("preview series = %+v, want short and long", result.Series)
	}
	if result.Series[0].Labels["window"] != "short" || !result.Series[0].Breached {
		t.Fatalf("short preview = %+v", result.Series[0])
	}
}
