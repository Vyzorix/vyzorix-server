package alert

import (
	"context"
	"encoding/base64"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/alert"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/uuid"
)

var (
	// ErrInvalidRule is returned when a rule payload fails validation.
	ErrInvalidRule = errors.New("invalid alert rule")
	// ErrRuleNotFound is returned when a rule does not exist.
	ErrRuleNotFound = errors.New("alert rule not found")
	// ErrRuleInUse is returned when a routing policy still references the rule.
	ErrRuleInUse = errors.New("alert rule is referenced by a notification policy")
	// ErrInstanceNotFound is returned when an instance key no longer exists.
	ErrInstanceNotFound = errors.New("alert instance not found")
	// ErrInvalidSilence is returned when a silence payload fails validation.
	ErrInvalidSilence = errors.New("invalid alert silence")
	// ErrSilenceNotFound is returned when a silence does not exist in the org.
	ErrSilenceNotFound = errors.New("alert silence not found")
)

// RuleInput carries the mutable fields of a rule create/update request.
type RuleInput struct {
	OrgID                 string
	Name                  string
	WebhookURL            string
	Labels                map[string]string
	Annotations           map[string]string
	Metric                alert.Metric
	Severity              alert.Severity
	GroupBy               alert.GroupBy
	Kind                  alert.RuleKind
	Condition             alert.Condition
	OnNoData              alert.NoDataPolicy
	OnError               alert.ErrorPolicy
	Threshold             float64
	SLOTarget             float64
	SLOWindowSeconds      int
	SLOShortWindowSeconds int
	SLOLongWindowSeconds  int
	ForSeconds            int
	NotifyIntervalSeconds int
	Enabled               bool
}

// RuleInputFromArgs builds RuleInput from GraphQL args map. Missing optional
// fields use zero defaults (ForSeconds, NotifyIntervalSeconds, WebhookURL).
func RuleInputFromArgs(args map[string]interface{}, orgID string) *RuleInput {
	in := &RuleInput{OrgID: orgID}
	if v, ok := args["name"].(string); ok {
		in.Name = v
	}
	if v, ok := args["webhookUrl"].(string); ok {
		in.WebhookURL = v
	}
	if v, ok := args["metric"].(string); ok {
		in.Metric = alert.Metric(v)
	}
	if v, ok := args["condition"].(string); ok {
		in.Condition = alert.Condition(v)
	}
	if v, ok := args["threshold"].(float64); ok {
		in.Threshold = v
	}
	if v, ok := args["forSeconds"].(int); ok {
		in.ForSeconds = v
	}
	if v, ok := args["notifyIntervalSeconds"].(int); ok {
		in.NotifyIntervalSeconds = v
	}
	if v, ok := args["onNoData"].(string); ok {
		in.OnNoData = alert.NoDataPolicy(v)
	}
	if v, ok := args["onError"].(string); ok {
		in.OnError = alert.ErrorPolicy(v)
	}
	if v, ok := args["severity"].(string); ok {
		in.Severity = alert.Severity(v)
	}
	if v, ok := args["groupBy"].(string); ok {
		in.GroupBy = alert.GroupBy(v)
	}
	if v, ok := args["kind"].(string); ok {
		in.Kind = alert.RuleKind(v)
	}
	if v, ok := args["sloTarget"].(float64); ok {
		in.SLOTarget = v
	}
	if v, ok := args["sloWindowSeconds"].(int); ok {
		in.SLOWindowSeconds = v
	}
	if v, ok := args["sloShortWindowSeconds"].(int); ok {
		in.SLOShortWindowSeconds = v
	}
	if v, ok := args["sloLongWindowSeconds"].(int); ok {
		in.SLOLongWindowSeconds = v
	}
	in.Labels = stringMapArg(args["labels"])
	in.Annotations = stringMapArg(args["annotations"])
	if v, ok := args["enabled"].(bool); ok {
		in.Enabled = v
	}
	return in
}

// stringMapArg normalizes a GraphQL JSON scalar (map[string]interface{}) or an
// already-typed map into a string map.
func stringMapArg(raw interface{}) map[string]string {
	switch value := raw.(type) {
	case map[string]string:
		return value
	case map[string]interface{}:
		out := make(map[string]string, len(value))
		for key, item := range value {
			if text, ok := item.(string); ok {
				out[key] = text
			}
		}
		return out
	default:
		return nil
	}
}

// InstanceView exposes one labeled instance series of a rule.
type InstanceView struct {
	EvaluatedAt    time.Time
	Since          time.Time
	AcknowledgedAt time.Time
	AssignedAt     time.Time
	SilencedUntil  time.Time
	Labels         map[string]string
	State          alert.State
	DeviceID       string
	AcknowledgedBy string
	AssignedTo     string
	Value          float64
}

// InstanceEntry is the flat active-instance row used by the Active tab.
type InstanceEntry struct {
	EvaluatedAt    time.Time
	Since          time.Time
	AcknowledgedAt time.Time
	AssignedAt     time.Time
	SilencedUntil  time.Time
	Labels         map[string]string
	ID             string
	RuleID         string
	RuleName       string
	Severity       alert.Severity
	State          alert.State
	DeviceID       string
	AcknowledgedBy string
	AssignedTo     string
	Value          float64
}

// InstanceFilter narrows the flat instance list.
type InstanceFilter struct {
	State           string
	RuleID          string
	LabelKey        string
	LabelValue      string
	DeviceClass     string
	Search          string
	IncludeInactive bool
}

// SummaryView is the org-wide alert summary.
type SummaryView struct {
	LastEvaluatedAt time.Time
	Firing          int
	Pending         int
	NoData          int
	Error           int
	Silenced        int
	Acknowledged    int
	RulesEnabled    int
	RulesDisabled   int
}

// SilenceInput carries a rule-wide or instance silence request.
type SilenceInput struct {
	RuleID     string
	LabelsHash string
	Reason     string
	StartsAt   time.Time
	EndsAt     time.Time
	CreatedBy  string
}

// RuleView pairs a rule with its runtime instance states (one per label set
// — usually a single empty-labels entry for estate aggregates).
type RuleView struct {
	Rule      *alert.Rule
	Instances []InstanceView
}

// PolicyReferenceChecker reports whether a routing policy still references a
// rule. The alert package defines the narrow port so it does not depend on the
// notification package.
type PolicyReferenceChecker interface {
	CountPoliciesReferencingRule(ctx context.Context, orgID, ruleID string) (int, error)
}

// Service provides org-scoped alert rule CRUD and history access.
type Service struct {
	rules      alert.Repository
	states     alert.StateRepository
	history    alert.HistoryRepository
	silences   alert.SilenceRepository
	policyRefs PolicyReferenceChecker
}

// SetPolicyReferenceChecker wires the routing-policy reference guard.
func (s *Service) SetPolicyReferenceChecker(checker PolicyReferenceChecker) {
	s.policyRefs = checker
}

// SetSilenceRepository wires silence reads and dispatch suppression.
func (s *Service) SetSilenceRepository(repo alert.SilenceRepository) {
	s.silences = repo
}

func NewService(rules alert.Repository, states alert.StateRepository, history alert.HistoryRepository) *Service {
	return &Service{rules: rules, states: states, history: history}
}

// History returns transition events for an org, optionally narrowed to a rule.
func (s *Service) History(ctx context.Context, orgID, ruleID string, limit int) ([]*alert.Event, error) {
	events, _, err := s.HistoryFiltered(ctx, orgID, alert.HistoryFilter{RuleID: ruleID, Limit: limit})
	return events, err
}

// HistoryFiltered returns a page of transition events and the total matching
// count for pagination.
func (s *Service) HistoryFiltered(ctx context.Context, orgID string, filter alert.HistoryFilter) ([]*alert.Event, int, error) {
	if s.history == nil {
		return nil, 0, nil
	}
	events, err := s.history.ListByOrgFiltered(ctx, orgID, filter)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.history.CountByOrgFiltered(ctx, orgID, filter)
	if err != nil {
		return nil, 0, err
	}
	return events, total, nil
}

// CreateRule validates and persists a new rule.
func (s *Service) CreateRule(ctx context.Context, in *RuleInput) (*alert.Rule, error) {
	now := time.Now()
	rule := &alert.Rule{
		ID:                    uuid.New(),
		CreatedAt:             now,
		UpdatedAt:             now,
		OrgID:                 in.OrgID,
		Name:                  in.Name,
		WebhookURL:            in.WebhookURL,
		Labels:                in.Labels,
		Annotations:           in.Annotations,
		Metric:                in.Metric,
		Severity:              in.Severity.Effective(),
		GroupBy:               in.GroupBy,
		Kind:                  in.Kind.Effective(),
		SLOTarget:             in.SLOTarget,
		SLOWindowSeconds:      in.SLOWindowSeconds,
		SLOShortWindowSeconds: in.SLOShortWindowSeconds,
		SLOLongWindowSeconds:  in.SLOLongWindowSeconds,
		Condition:             in.Condition,
		Threshold:             in.Threshold,
		ForSeconds:            in.ForSeconds,
		NotifyIntervalSeconds: in.NotifyIntervalSeconds,
		OnNoData:              in.OnNoData,
		OnError:               in.OnError,
		Enabled:               in.Enabled,
	}
	if err := rule.Validate(); err != nil {
		return nil, errors.Join(ErrInvalidRule, err)
	}
	if err := s.rules.Save(ctx, rule); err != nil {
		return nil, err
	}
	return rule, nil
}

// UpdateRule replaces the mutable fields of an existing rule. Disabling a
// rule clears its instances so it leaves no stale firing state behind.
func (s *Service) UpdateRule(ctx context.Context, orgID, id string, in *RuleInput) (*alert.Rule, error) {
	rule, err := s.getScoped(ctx, orgID, id)
	if err != nil {
		return nil, err
	}

	rule.Name = in.Name
	rule.WebhookURL = in.WebhookURL
	rule.Labels = in.Labels
	rule.Annotations = in.Annotations
	rule.Metric = in.Metric
	rule.Severity = in.Severity.Effective()
	rule.GroupBy = in.GroupBy
	rule.Kind = in.Kind.Effective()
	rule.SLOTarget = in.SLOTarget
	rule.SLOWindowSeconds = in.SLOWindowSeconds
	rule.SLOShortWindowSeconds = in.SLOShortWindowSeconds
	rule.SLOLongWindowSeconds = in.SLOLongWindowSeconds
	rule.Condition = in.Condition
	rule.Threshold = in.Threshold
	rule.ForSeconds = in.ForSeconds
	rule.NotifyIntervalSeconds = in.NotifyIntervalSeconds
	rule.OnNoData = in.OnNoData
	rule.OnError = in.OnError
	rule.Enabled = in.Enabled
	rule.UpdatedAt = time.Now()

	if err := rule.Validate(); err != nil {
		return nil, errors.Join(ErrInvalidRule, err)
	}
	if err := s.rules.Save(ctx, rule); err != nil {
		return nil, err
	}
	if !rule.Enabled {
		if err := s.states.DeleteByRuleID(ctx, rule.ID); err != nil {
			return nil, err
		}
	}
	return rule, nil
}

// DeleteRule removes a rule and its instances.
func (s *Service) DeleteRule(ctx context.Context, orgID, id string) error {
	if _, err := s.getScoped(ctx, orgID, id); err != nil {
		return err
	}
	if s.policyRefs != nil {
		count, err := s.policyRefs.CountPoliciesReferencingRule(ctx, orgID, id)
		if err != nil {
			return err
		}
		if count > 0 {
			return ErrRuleInUse
		}
	}
	deleted, err := s.rules.Delete(ctx, id)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrRuleNotFound
	}
	return nil
}

// GetRule returns one rule with its instance states.
func (s *Service) GetRule(ctx context.Context, orgID, id string) (*RuleView, error) {
	rule, err := s.getScoped(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	return s.view(ctx, rule)
}

// ListRules returns all rules of an org with their instance states.
func (s *Service) ListRules(ctx context.Context, orgID string) ([]*RuleView, error) {
	rules, err := s.rules.ListByOrg(ctx, orgID)
	if err != nil {
		return nil, err
	}
	instances, err := s.states.ListByOrg(ctx, orgID)
	if err != nil {
		return nil, err
	}

	silences, _ := s.activeSilences(ctx, orgID)
	views := make([]*RuleView, 0, len(rules))
	for _, rule := range rules {
		v := &RuleView{Rule: rule}
		for _, inst := range instances[rule.ID] {
			v.Instances = append(v.Instances, toInstanceView(inst, silences))
		}
		views = append(views, v)
	}
	return views, nil
}

func (s *Service) getScoped(ctx context.Context, orgID, id string) (*alert.Rule, error) {
	rule, err := s.rules.GetByID(ctx, id)
	if errors.Is(err, alert.ErrNotFound) {
		return nil, ErrRuleNotFound
	}
	if err != nil {
		return nil, err
	}
	if rule.OrgID != orgID {
		return nil, ErrRuleNotFound
	}
	return rule, nil
}

func (s *Service) view(ctx context.Context, rule *alert.Rule) (*RuleView, error) {
	instances, err := s.states.GetByRuleID(ctx, rule.ID)
	if err != nil {
		return nil, err
	}
	silences, _ := s.activeSilences(ctx, rule.OrgID)
	v := &RuleView{Rule: rule}
	for _, inst := range instances {
		v.Instances = append(v.Instances, toInstanceView(inst, silences))
	}
	return v, nil
}

func toInstanceView(inst *alert.Instance, silences []*alert.Silence) InstanceView {
	return InstanceView{
		Labels:         inst.Labels,
		State:          inst.State,
		Value:          inst.LastValue,
		DeviceID:       inst.Labels["device_id"],
		EvaluatedAt:    inst.LastEvaluated,
		Since:          inst.Since,
		AcknowledgedAt: inst.AcknowledgedAt,
		AcknowledgedBy: inst.AcknowledgedBy,
		AssignedAt:     inst.AssignedAt,
		AssignedTo:     inst.AssignedTo,
		SilencedUntil:  silenceUntil(silences, inst.RuleID, inst.LabelsHash()),
	}
}

func silenceUntil(silences []*alert.Silence, ruleID, labelsHash string) time.Time {
	var until time.Time
	for _, silence := range silences {
		if silence.Matches(ruleID, labelsHash) && silence.EndsAt.After(until) {
			until = silence.EndsAt
		}
	}
	return until
}

func (s *Service) activeSilences(ctx context.Context, orgID string) ([]*alert.Silence, error) {
	if s.silences == nil {
		return nil, nil
	}
	return s.silences.ListActiveByOrg(ctx, orgID, time.Now())
}

// InstanceID encodes a rule + labels hash into one URL-safe identifier.
func InstanceID(ruleID, labelsHash string) string {
	return ruleID + "." + base64.RawURLEncoding.EncodeToString([]byte(labelsHash))
}

// ParseInstanceID splits an InstanceID back into its rule and labels hash.
func ParseInstanceID(id string) (ruleID, labelsHash string, err error) {
	idx := strings.Index(id, ".")
	if idx <= 0 {
		return "", "", errors.New("invalid instance id")
	}
	decoded, err := base64.RawURLEncoding.DecodeString(id[idx+1:])
	if err != nil {
		return "", "", errors.New("invalid instance id")
	}
	return id[:idx], string(decoded), nil
}

// ListInstances returns the flat active-instance rows for the Active tab.
func (s *Service) ListInstances(ctx context.Context, orgID string, filter InstanceFilter) ([]InstanceEntry, error) {
	rules, err := s.rules.ListByOrg(ctx, orgID)
	if err != nil {
		return nil, err
	}
	instances, err := s.states.ListByOrg(ctx, orgID)
	if err != nil {
		return nil, err
	}
	silences, _ := s.activeSilences(ctx, orgID)

	term := strings.ToLower(strings.TrimSpace(filter.Search))
	entries := make([]InstanceEntry, 0)
	for _, rule := range rules {
		if filter.RuleID != "" && rule.ID != filter.RuleID {
			continue
		}
		for _, inst := range instances[rule.ID] {
			if inst.State == alert.StateInactive && !filter.IncludeInactive {
				continue
			}
			if filter.State != "" && filter.State != "all" && string(inst.State) != filter.State {
				continue
			}
			if filter.LabelKey != "" && inst.Labels[filter.LabelKey] != filter.LabelValue {
				continue
			}
			if filter.DeviceClass != "" && inst.Labels["device_class"] != filter.DeviceClass {
				continue
			}
			if term != "" && !instanceMatches(rule, inst, term) {
				continue
			}
			entries = append(entries, InstanceEntry{
				ID:             InstanceID(rule.ID, inst.LabelsHash()),
				RuleID:         rule.ID,
				RuleName:       rule.Name,
				Severity:       rule.Severity.Effective(),
				Labels:         inst.Labels,
				State:          inst.State,
				Value:          inst.LastValue,
				DeviceID:       inst.Labels["device_id"],
				Since:          inst.Since,
				EvaluatedAt:    inst.LastEvaluated,
				AcknowledgedAt: inst.AcknowledgedAt,
				AcknowledgedBy: inst.AcknowledgedBy,
				AssignedAt:     inst.AssignedAt,
				AssignedTo:     inst.AssignedTo,
				SilencedUntil:  silenceUntil(silences, rule.ID, inst.LabelsHash()),
			})
		}
	}

	sort.SliceStable(entries, func(i, j int) bool {
		left, right := stateRank(entries[i].State), stateRank(entries[j].State)
		if left != right {
			return left < right
		}
		if entries[i].RuleName != entries[j].RuleName {
			return entries[i].RuleName < entries[j].RuleName
		}
		return alert.LabelsHash(entries[i].Labels) < alert.LabelsHash(entries[j].Labels)
	})
	return entries, nil
}

func instanceMatches(rule *alert.Rule, inst *alert.Instance, term string) bool {
	if strings.Contains(strings.ToLower(rule.Name), term) {
		return true
	}
	for key, value := range inst.Labels {
		if strings.Contains(strings.ToLower(key+"="+value), term) {
			return true
		}
	}
	return false
}

func stateRank(state alert.State) int {
	switch state {
	case alert.StateFiring:
		return 0
	case alert.StatePending:
		return 1
	case alert.StateError:
		return 2
	case alert.StateNoData:
		return 3
	default:
		return 4
	}
}

// Summary returns org-wide counts for the overview cards.
func (s *Service) Summary(ctx context.Context, orgID string) (*SummaryView, error) {
	rules, err := s.rules.ListByOrg(ctx, orgID)
	if err != nil {
		return nil, err
	}
	instances, err := s.states.ListByOrg(ctx, orgID)
	if err != nil {
		return nil, err
	}
	silences, _ := s.activeSilences(ctx, orgID)
	now := time.Now()

	view := &SummaryView{}
	for _, rule := range rules {
		if rule.Enabled {
			view.RulesEnabled++
		} else {
			view.RulesDisabled++
		}
	}
	for _, byLabels := range instances {
		for _, inst := range byLabels {
			switch inst.State {
			case alert.StateFiring:
				view.Firing++
			case alert.StatePending:
				view.Pending++
			case alert.StateNoData:
				view.NoData++
			case alert.StateError:
				view.Error++
			case alert.StateInactive:
				// Healthy instances are not counted; the summary tracks only trouble.
			}
			if !inst.AcknowledgedAt.IsZero() {
				view.Acknowledged++
			}
			if silenceUntil(silences, inst.RuleID, inst.LabelsHash()).After(now) {
				view.Silenced++
			}
			if inst.LastEvaluated.After(view.LastEvaluatedAt) {
				view.LastEvaluatedAt = inst.LastEvaluated
			}
		}
	}
	return view, nil
}

// AcknowledgeInstance records the operator acknowledgement on one instance.
func (s *Service) AcknowledgeInstance(ctx context.Context, orgID, instanceID, userID string) error {
	ruleID, labelsHash, err := ParseInstanceID(instanceID)
	if err != nil {
		return err
	}
	rule, err := s.getScoped(ctx, orgID, ruleID)
	if err != nil {
		return err
	}
	instances, err := s.states.GetByRuleID(ctx, rule.ID)
	if err != nil {
		return err
	}
	if _, ok := instances[labelsHash]; !ok {
		return ErrInstanceNotFound
	}
	return s.states.Acknowledge(ctx, rule.ID, labelsHash, userID, time.Now())
}

// AssignInstance sets instance ownership; an empty userID unassigns.
func (s *Service) AssignInstance(ctx context.Context, orgID, instanceID, userID string) error {
	ruleID, labelsHash, err := ParseInstanceID(instanceID)
	if err != nil {
		return err
	}
	rule, err := s.getScoped(ctx, orgID, ruleID)
	if err != nil {
		return err
	}
	instances, err := s.states.GetByRuleID(ctx, rule.ID)
	if err != nil {
		return err
	}
	if _, ok := instances[labelsHash]; !ok {
		return ErrInstanceNotFound
	}
	return s.states.Assign(ctx, rule.ID, labelsHash, userID, time.Now())
}

// CreateSilence silences a rule (LabelsHash empty) or one instance.
func (s *Service) CreateSilence(ctx context.Context, orgID string, in *SilenceInput) (*alert.Silence, error) {
	rule, err := s.getScoped(ctx, orgID, in.RuleID)
	if err != nil {
		return nil, err
	}
	if in.LabelsHash != "" {
		instances, err := s.states.GetByRuleID(ctx, rule.ID)
		if err != nil {
			return nil, err
		}
		if _, ok := instances[in.LabelsHash]; !ok {
			return nil, ErrInstanceNotFound
		}
	}
	now := time.Now()
	silence := &alert.Silence{
		ID:         uuid.New(),
		OrgID:      orgID,
		RuleID:     rule.ID,
		LabelsHash: in.LabelsHash,
		Reason:     in.Reason,
		CreatedBy:  in.CreatedBy,
		StartsAt:   in.StartsAt,
		EndsAt:     in.EndsAt,
		CreatedAt:  now,
	}
	if silence.StartsAt.IsZero() {
		silence.StartsAt = now
	}
	if err := silence.Validate(now); err != nil {
		return nil, errors.Join(ErrInvalidSilence, err)
	}
	if s.silences == nil {
		return nil, errors.New("silence storage is not configured")
	}
	if err := s.silences.Save(ctx, silence); err != nil {
		return nil, err
	}
	return silence, nil
}

// ListSilences returns active and upcoming silences for the org. Upcoming rows
// are maintenance windows.
func (s *Service) ListSilences(ctx context.Context, orgID string) ([]*alert.Silence, error) {
	if s.silences == nil {
		return nil, nil
	}
	return s.silences.ListByOrg(ctx, orgID, time.Now())
}

// DeleteSilence ends a silence early.
func (s *Service) DeleteSilence(ctx context.Context, orgID, id string) error {
	if s.silences == nil {
		return ErrSilenceNotFound
	}
	silence, err := s.silences.GetByID(ctx, id)
	if errors.Is(err, alert.ErrSilenceNotFound) {
		return ErrSilenceNotFound
	}
	if err != nil {
		return err
	}
	if silence.OrgID != orgID {
		return ErrSilenceNotFound
	}
	deleted, err := s.silences.Delete(ctx, id)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrSilenceNotFound
	}
	return nil
}
