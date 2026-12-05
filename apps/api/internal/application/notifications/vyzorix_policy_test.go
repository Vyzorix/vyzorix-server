package notifications

import (
	"context"
	"errors"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/alert"
	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
)

// routingChannel records which contact point received a message.
type routingChannel struct {
	delivered []string
}

func (c *routingChannel) Send(_ context.Context, cp *notificationdomain.ContactPoint, _ *notificationdomain.Message) error {
	c.delivered = append(c.delivered, cp.ID)
	return nil
}

// stubPolicyRepo is an in-memory PolicyRepository.
type stubPolicyRepo struct {
	policies []*notificationdomain.Policy
}

func (r *stubPolicyRepo) Save(context.Context, *notificationdomain.Policy) error { return nil }

func (r *stubPolicyRepo) GetByID(_ context.Context, id string) (*notificationdomain.Policy, error) {
	for _, policy := range r.policies {
		if policy.ID == id {
			return policy, nil
		}
	}
	return nil, notificationdomain.ErrPolicyNotFound
}

func (r *stubPolicyRepo) ListByOrg(context.Context, string) ([]*notificationdomain.Policy, error) {
	return r.policies, nil
}

func (r *stubPolicyRepo) ListEnabledByOrg(context.Context, string) ([]*notificationdomain.Policy, error) {
	enabled := make([]*notificationdomain.Policy, 0, len(r.policies))
	for _, policy := range r.policies {
		if policy.Enabled {
			enabled = append(enabled, policy)
		}
	}
	return enabled, nil
}

func (r *stubPolicyRepo) Delete(context.Context, string) (bool, error) { return true, nil }

func TestPolicyMatchesSeverityRuleAndLabels(t *testing.T) {
	policy := &notificationdomain.Policy{
		Enabled:     true,
		RuleID:      "",
		Severities:  []string{notificationdomain.PolicySeverityCritical},
		MatchLabels: map[string]string{"team": "platform"},
	}

	cases := []struct {
		name     string
		ruleID   string
		severity string
		labels   map[string]string
		want     bool
	}{
		{"matching severity and label", "rule-1", "critical", map[string]string{"team": "platform"}, true},
		{"wrong severity", "rule-1", "warning", map[string]string{"team": "platform"}, false},
		{"missing label", "rule-1", "critical", map[string]string{"team": "database"}, false},
		{"extra labels still match", "rule-1", "critical", map[string]string{"team": "platform", "device_class": "tablet"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := policy.Matches(tc.ruleID, tc.severity, tc.labels); got != tc.want {
				t.Fatalf("Matches() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPolicyRuleFilterIsExact(t *testing.T) {
	policy := &notificationdomain.Policy{Enabled: true, RuleID: "rule-1"}
	if !policy.Matches("rule-1", "warning", nil) {
		t.Fatal("the policy should match its own rule")
	}
	if policy.Matches("rule-2", "warning", nil) {
		t.Fatal("the policy must not match another rule")
	}
}

func TestRouterKeepsLegacyFallbackWhenNoPolicies(t *testing.T) {
	router := NewRouter(&stubPolicyRepo{})

	ids, matched, err := router.Route(context.Background(), "org-1", "rule-1", "warning", nil)
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if matched {
		t.Fatal("no policies must not claim routing")
	}
	if len(ids) != 0 {
		t.Fatalf("ids = %v, want none", ids)
	}
}

func TestRouterFirstMatchWins(t *testing.T) {
	repo := &stubPolicyRepo{policies: []*notificationdomain.Policy{
		{
			ID:              "critical",
			Enabled:         true,
			Severities:      []string{"critical"},
			ContactPointIDs: []string{"cp-critical"},
		},
		{
			ID:              "catch-all",
			Enabled:         true,
			ContactPointIDs: []string{"cp-default"},
		},
	}}
	router := NewRouter(repo)

	ids, matched, err := router.Route(context.Background(), "org-1", "rule-1", "critical", nil)
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if !matched || len(ids) != 1 || ids[0] != "cp-critical" {
		t.Fatalf("critical route = %v matched=%v, want [cp-critical] matched=true", ids, matched)
	}

	ids, matched, err = router.Route(context.Background(), "org-1", "rule-1", "warning", nil)
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if !matched || len(ids) != 1 || ids[0] != "cp-default" {
		t.Fatalf("warning route = %v matched=%v, want [cp-default] matched=true", ids, matched)
	}
}

func TestRouterDropsWhenPoliciesExistButNoneMatch(t *testing.T) {
	repo := &stubPolicyRepo{policies: []*notificationdomain.Policy{
		{ID: "critical", Enabled: true, Severities: []string{"critical"}, ContactPointIDs: []string{"cp-1"}},
	}}
	router := NewRouter(repo)

	ids, matched, err := router.Route(context.Background(), "org-1", "rule-1", "warning", nil)
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if !matched {
		t.Fatal("a configured policy set must claim routing even with no match")
	}
	if len(ids) != 0 {
		t.Fatalf("ids = %v, want none (dropped)", ids)
	}
}

func TestSendToPointIDsSkipsDisabledCrossOrgAndMissing(t *testing.T) {
	channel := &routingChannel{}
	repo := &stubPointRepo{points: []*notificationdomain.ContactPoint{
		{ID: "cp-1", OrgID: "org-1", Channel: notificationdomain.ChannelTypeWebhook, Enabled: true},
		{ID: "cp-disabled", OrgID: "org-1", Channel: notificationdomain.ChannelTypeWebhook, Enabled: false},
		{ID: "cp-other", OrgID: "org-2", Channel: notificationdomain.ChannelTypeWebhook, Enabled: true},
	}}
	dispatcher := NewDispatcher(repo, nil,
		map[notificationdomain.ChannelType]notificationdomain.Channel{notificationdomain.ChannelTypeWebhook: channel}, nil)

	sent, err := dispatcher.SendToPointIDs(context.Background(), "org-1",
		[]string{"cp-1", "cp-disabled", "cp-other", "cp-missing", "cp-1"},
		&notificationdomain.Message{Subject: "alert"})
	if err != nil {
		t.Fatalf("SendToPointIDs: %v", err)
	}
	if sent != 1 {
		t.Fatalf("sent = %d, want 1", sent)
	}
	if len(channel.delivered) != 1 || channel.delivered[0] != "cp-1" {
		t.Fatalf("delivered = %v, want [cp-1]", channel.delivered)
	}
}

func TestAlertNotifierRoutesThroughPolicy(t *testing.T) {
	channel := &routingChannel{}
	pointRepo := &stubPointRepo{points: []*notificationdomain.ContactPoint{
		{ID: "cp-critical", OrgID: "org-1", Channel: notificationdomain.ChannelTypeWebhook, Enabled: true},
		{ID: "cp-default", OrgID: "org-1", Channel: notificationdomain.ChannelTypeWebhook, Enabled: true},
	}}
	policyRepo := &stubPolicyRepo{policies: []*notificationdomain.Policy{
		{ID: "critical", Enabled: true, Severities: []string{"critical"}, ContactPointIDs: []string{"cp-critical"}},
	}}
	dispatcher := NewDispatcher(pointRepo, nil,
		map[notificationdomain.ChannelType]notificationdomain.Channel{notificationdomain.ChannelTypeWebhook: channel}, nil)
	notifier := NewAlertNotifierAdapter(dispatcher, NewRouter(policyRepo))

	rule := &alert.Rule{
		ID:       "rule-1",
		OrgID:    "org-1",
		Name:     "cpu",
		Metric:   alert.MetricDeviceCPUPercent,
		Severity: alert.SeverityCritical,
		Labels:   map[string]string{"team": "platform"},
	}
	transition := &alert.Transition{From: alert.StateInactive, To: alert.StateFiring, Value: 91}
	if err := notifier.Notify(context.Background(), &alert.Notification{Rule: rule, Transition: transition}); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if len(channel.delivered) != 1 || channel.delivered[0] != "cp-critical" {
		t.Fatalf("delivered = %v, want [cp-critical]", channel.delivered)
	}
}

func TestAlertNotifierFallsBackWhenNoPolicies(t *testing.T) {
	channel := &routingChannel{}
	pointRepo := &stubPointRepo{points: []*notificationdomain.ContactPoint{
		{ID: "cp-1", OrgID: "org-1", Channel: notificationdomain.ChannelTypeWebhook, Enabled: true},
		{ID: "cp-2", OrgID: "org-1", Channel: notificationdomain.ChannelTypeWebhook, Enabled: true},
	}}
	dispatcher := NewDispatcher(pointRepo, nil,
		map[notificationdomain.ChannelType]notificationdomain.Channel{notificationdomain.ChannelTypeWebhook: channel}, nil)
	notifier := NewAlertNotifierAdapter(dispatcher, NewRouter(&stubPolicyRepo{}))

	rule := &alert.Rule{ID: "rule-1", OrgID: "org-1", Name: "cpu", Metric: alert.MetricDeviceCPUPercent}
	transition := &alert.Transition{From: alert.StateInactive, To: alert.StateFiring, Value: 91}
	if err := notifier.Notify(context.Background(), &alert.Notification{Rule: rule, Transition: transition}); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if len(channel.delivered) != 2 {
		t.Fatalf("delivered = %v, want both enabled points", channel.delivered)
	}
}

// countingNotifier records how often it was called.
type countingNotifier struct {
	calls int
	err   error
}

func (n *countingNotifier) Notify(context.Context, *alert.Notification) error {
	n.calls++
	return n.err
}

func TestMultiNotifierFansOutAndJoinsErrors(t *testing.T) {
	first := &countingNotifier{}
	failing := &countingNotifier{err: errors.New("boom")}
	last := &countingNotifier{}

	multi := NewMultiNotifier(first, nil, failing, last)
	err := multi.Notify(context.Background(), &alert.Notification{})
	if err == nil {
		t.Fatal("expected the failing notifier's error to surface")
	}
	if first.calls != 1 || last.calls != 1 {
		t.Fatalf("calls = %d/%d, want both notifiers to run", first.calls, last.calls)
	}
}

func TestPolicyRejectsEmptyMatchLabelValue(t *testing.T) {
	policy := &notificationdomain.Policy{
		OrgID:           "org-1",
		Name:            "empty matcher",
		Enabled:         true,
		ContactPointIDs: []string{"cp-1"},
		MatchLabels:     map[string]string{"team": " "},
	}
	if err := policy.Validate(); err == nil {
		t.Fatal("an empty match-label value must be rejected: an absent label reads as empty")
	}
}

func TestRouterCacheInvalidatesOnWrite(t *testing.T) {
	repo := &stubPolicyRepo{policies: []*notificationdomain.Policy{
		{ID: "critical", Enabled: true, Severities: []string{"critical"}, ContactPointIDs: []string{"cp-critical"}},
	}}
	router := NewRouter(repo)

	ids, matched, err := router.Route(context.Background(), "org-1", "rule-1", "critical", nil)
	if err != nil || !matched || len(ids) != 1 || ids[0] != "cp-critical" {
		t.Fatalf("initial route = %v matched=%v err=%v", ids, matched, err)
	}

	repo.policies = []*notificationdomain.Policy{
		{ID: "warning", Enabled: true, Severities: []string{"warning"}, ContactPointIDs: []string{"cp-warning"}},
	}
	router.Invalidate("org-1")

	ids, matched, err = router.Route(context.Background(), "org-1", "rule-1", "critical", nil)
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if !matched || len(ids) != 0 {
		t.Fatalf("after invalidation route = %v matched=%v, want a drop", ids, matched)
	}
}

type stubPolicyRefs struct {
	count int
}

func (s stubPolicyRefs) CountPoliciesReferencingContactPoint(context.Context, string, string) (int, error) {
	return s.count, nil
}

func TestContactPointDeleteIsBlockedWhileReferenced(t *testing.T) {
	service := NewService(&stubPointRepo{points: []*notificationdomain.ContactPoint{
		{ID: "cp-1", OrgID: "org-1", Channel: notificationdomain.ChannelTypeWebhook, Enabled: true},
	}})
	service.SetPolicyReferenceChecker(stubPolicyRefs{count: 1})

	if err := service.Delete(context.Background(), "org-1", "cp-1"); !errors.Is(err, ErrContactPointInUse) {
		t.Fatalf("Delete error = %v, want ErrContactPointInUse", err)
	}
}
