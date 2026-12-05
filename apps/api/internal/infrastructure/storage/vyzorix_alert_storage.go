package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	alert "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/alert"
)

// AlertRuleRepository is the SQL persistence for alert rules.
type AlertRuleRepository struct {
	db *sql.DB
}

// NewAlertRuleRepository creates a new AlertRuleRepository.
func NewAlertRuleRepository(db *sql.DB) *AlertRuleRepository {
	return &AlertRuleRepository{db: db}
}

// Save upserts a rule.
func (r *AlertRuleRepository) Save(ctx context.Context, rule *alert.Rule) error {
	labelsJSON, err := json.Marshal(rule.Labels)
	if err != nil {
		return err
	}
	annotationsJSON, err := json.Marshal(rule.Annotations)
	if err != nil {
		return err
	}
	if len(rule.Labels) == 0 {
		labelsJSON = []byte("{}")
	}
	if len(rule.Annotations) == 0 {
		annotationsJSON = []byte("{}")
	}

	query := `
		INSERT INTO alert_rules (id, org_id, name, metric, condition, threshold, for_seconds, notify_interval_seconds, on_no_data, on_error, severity, group_by, kind, slo_target, slo_window_seconds, slo_short_window_seconds, slo_long_window_seconds, labels, annotations, enabled, webhook_url, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			metric = excluded.metric,
			condition = excluded.condition,
			threshold = excluded.threshold,
			for_seconds = excluded.for_seconds,
			notify_interval_seconds = excluded.notify_interval_seconds,
			on_no_data = excluded.on_no_data,
			on_error = excluded.on_error,
			severity = excluded.severity,
			group_by = excluded.group_by,
			kind = excluded.kind,
			slo_target = excluded.slo_target,
			slo_window_seconds = excluded.slo_window_seconds,
			slo_short_window_seconds = excluded.slo_short_window_seconds,
			slo_long_window_seconds = excluded.slo_long_window_seconds,
			labels = excluded.labels,
			annotations = excluded.annotations,
			enabled = excluded.enabled,
			webhook_url = excluded.webhook_url,
			updated_at = excluded.updated_at
	`
	enabled := 0
	if rule.Enabled {
		enabled = 1
	}
	_, err = r.db.ExecContext(ctx, query,
		rule.ID, rule.OrgID, rule.Name, string(rule.Metric), string(rule.Condition),
		rule.Threshold, rule.ForSeconds, rule.NotifyIntervalSeconds,
		string(rule.OnNoData), string(rule.OnError), string(rule.Severity.Effective()),
		string(rule.GroupBy), string(rule.Kind.Effective()), rule.SLOTarget, rule.SLOWindowSeconds,
		rule.SLOShortWindowSeconds, rule.SLOLongWindowSeconds,
		string(labelsJSON), string(annotationsJSON), enabled, rule.WebhookURL,
		rule.CreatedAt.UnixMilli(), rule.UpdatedAt.UnixMilli(),
	)
	return err
}

const alertRuleColumns = `id, org_id, name, metric, condition, threshold, for_seconds, notify_interval_seconds, on_no_data, on_error, severity, group_by, kind, slo_target, slo_window_seconds, slo_short_window_seconds, slo_long_window_seconds, labels, annotations, enabled, webhook_url, created_at, updated_at`

func scanAlertRule(scanner interface{ Scan(...any) error }) (*alert.Rule, error) {
	var rule alert.Rule
	var metric, condition, onNoData, onError, severity, groupBy, kind, labelsJSON, annotationsJSON string
	var sloTarget float64
	var sloWindow, sloShort, sloLong int
	var enabled int
	var createdAt, updatedAt int64
	err := scanner.Scan(
		&rule.ID, &rule.OrgID, &rule.Name, &metric, &condition,
		&rule.Threshold, &rule.ForSeconds, &rule.NotifyIntervalSeconds,
		&onNoData, &onError, &severity, &groupBy, &kind, &sloTarget, &sloWindow, &sloShort, &sloLong,
		&labelsJSON, &annotationsJSON, &enabled, &rule.WebhookURL,
		&createdAt, &updatedAt,
	)
	if err != nil {
		return nil, err
	}
	rule.Metric = alert.Metric(metric)
	rule.Condition = alert.Condition(condition)
	rule.OnNoData = alert.NoDataPolicy(onNoData)
	rule.OnError = alert.ErrorPolicy(onError)
	rule.Severity = alert.Severity(severity).Effective()
	rule.GroupBy = alert.GroupBy(groupBy)
	rule.Kind = alert.RuleKind(kind).Effective()
	rule.SLOTarget = sloTarget
	rule.SLOWindowSeconds = sloWindow
	rule.SLOShortWindowSeconds = sloShort
	rule.SLOLongWindowSeconds = sloLong
	rule.Enabled = enabled == 1
	rule.CreatedAt = time.UnixMilli(createdAt)
	rule.UpdatedAt = time.UnixMilli(updatedAt)
	if labelsJSON != "" && labelsJSON != "{}" {
		if err := json.Unmarshal([]byte(labelsJSON), &rule.Labels); err != nil {
			return nil, err
		}
	}
	if annotationsJSON != "" && annotationsJSON != "{}" {
		if err := json.Unmarshal([]byte(annotationsJSON), &rule.Annotations); err != nil {
			return nil, err
		}
	}
	return &rule, nil
}

// GetByID returns a rule or alert.ErrNotFound.
func (r *AlertRuleRepository) GetByID(ctx context.Context, id string) (*alert.Rule, error) {
	rule, err := scanAlertRule(r.db.QueryRowContext(ctx,
		`SELECT `+alertRuleColumns+` FROM alert_rules WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, alert.ErrNotFound
	}
	return rule, err
}

// ListByOrg returns all rules of an org ordered by name.
func (r *AlertRuleRepository) ListByOrg(ctx context.Context, orgID string) ([]*alert.Rule, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+alertRuleColumns+` FROM alert_rules WHERE org_id = ? ORDER BY name`, orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var rules []*alert.Rule
	for rows.Next() {
		rule, err := scanAlertRule(rows)
		if err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}

// ListEnabled returns all enabled rules across orgs.
func (r *AlertRuleRepository) ListEnabled(ctx context.Context) ([]*alert.Rule, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+alertRuleColumns+` FROM alert_rules WHERE enabled = 1 ORDER BY org_id, name`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var rules []*alert.Rule
	for rows.Next() {
		rule, err := scanAlertRule(rows)
		if err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}

// Delete removes a rule and all its instances, returning whether the rule
// existed.
func (r *AlertRuleRepository) Delete(ctx context.Context, id string) (bool, error) {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM alert_instances WHERE rule_id = ?`, id); err != nil {
		return false, err
	}
	res, err := r.db.ExecContext(ctx, `DELETE FROM alert_rules WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// AlertStateRepository is the SQL persistence for labeled alert instances.
type AlertStateRepository struct {
	db *sql.DB
}

// NewAlertStateRepository creates a new AlertStateRepository.
func NewAlertStateRepository(db *sql.DB) *AlertStateRepository {
	return &AlertStateRepository{db: db}
}

const alertInstanceColumns = `rule_id, labels_hash, labels, state, since, last_evaluated, last_value, last_notified_at, acknowledged_at, acknowledged_by, assigned_to, assigned_at`

// alertInstanceColumnsQualified is the same list with the alert_instances alias
// applied; alert_rules now also has a labels column, so an unqualified list
// would be ambiguous in the org-wide join.
const alertInstanceColumnsQualified = `i.rule_id, i.labels_hash, i.labels, i.state, i.since, i.last_evaluated, i.last_value, i.last_notified_at, i.acknowledged_at, i.acknowledged_by, i.assigned_to, i.assigned_at`

// GetByRuleID returns every instance of a rule keyed by labels hash.
func (r *AlertStateRepository) GetByRuleID(ctx context.Context, ruleID string) (map[string]*alert.Instance, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+alertInstanceColumns+` FROM alert_instances WHERE rule_id = ?`, ruleID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	instances := make(map[string]*alert.Instance)
	for rows.Next() {
		inst, err := scanAlertInstance(rows)
		if err != nil {
			return nil, err
		}
		instances[alert.LabelsHash(inst.Labels)] = inst
	}
	return instances, rows.Err()
}

// Upsert saves one instance keyed by rule ID + labels hash.
func (r *AlertStateRepository) Upsert(ctx context.Context, inst *alert.Instance) error {
	labelsJSON, err := json.Marshal(inst.Labels)
	if err != nil {
		return err
	}
	if len(inst.Labels) == 0 {
		labelsJSON = []byte("{}")
	}
	query := `
		INSERT INTO alert_instances (rule_id, labels_hash, labels, state, since, last_evaluated, last_value, last_notified_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(rule_id, labels_hash) DO UPDATE SET
			labels = excluded.labels,
			state = excluded.state,
			since = excluded.since,
			last_evaluated = excluded.last_evaluated,
			last_value = excluded.last_value,
			last_notified_at = excluded.last_notified_at
	`
	// Acknowledgement is written only by Acknowledge; evaluation must not
	// overwrite a concurrent acknowledgement with a stale loaded value.
	_, err = r.db.ExecContext(ctx, query,
		inst.RuleID, alert.LabelsHash(inst.Labels), labelsJSON, string(inst.State),
		inst.Since.UnixMilli(), inst.LastEvaluated.UnixMilli(),
		inst.LastValue, inst.LastNotifiedAt.UnixMilli(),
	)
	return err
}

// ListByOrg returns instances joined to the org's rules, grouped by rule ID
// then labels hash.
func (r *AlertStateRepository) ListByOrg(ctx context.Context, orgID string) (map[string]map[string]*alert.Instance, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+alertInstanceColumnsQualified+`
		FROM alert_instances i
		JOIN alert_rules ar ON ar.id = i.rule_id
		WHERE ar.org_id = ?
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	instances := make(map[string]map[string]*alert.Instance)
	for rows.Next() {
		inst, err := scanAlertInstance(rows)
		if err != nil {
			return nil, err
		}
		if instances[inst.RuleID] == nil {
			instances[inst.RuleID] = make(map[string]*alert.Instance)
		}
		instances[inst.RuleID][alert.LabelsHash(inst.Labels)] = inst
	}
	return instances, rows.Err()
}

// CountActiveForDevice returns the number of firing alert instances whose
// labels name deviceID in orgID. It is the overview aggregate's active-alert
// count.
func (r *AlertStateRepository) CountActiveForDevice(ctx context.Context, orgID, deviceID string) (int, error) {
	instances, err := r.ListByOrg(ctx, orgID)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, byLabels := range instances {
		for _, inst := range byLabels {
			if inst != nil && inst.State == alert.StateFiring && inst.Labels["device_id"] == deviceID {
				count++
			}
		}
	}
	return count, nil
}

// Acknowledge records who acknowledged an instance and when.
func (r *AlertStateRepository) Acknowledge(ctx context.Context, ruleID, labelsHash, userID string, at time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE alert_instances SET acknowledged_at = ?, acknowledged_by = ? WHERE rule_id = ? AND labels_hash = ?`,
		at.UnixMilli(), userID, ruleID, labelsHash,
	)
	return err
}

// Assign records instance ownership; an empty userID unassigns.
func (r *AlertStateRepository) Assign(ctx context.Context, ruleID, labelsHash, userID string, at time.Time) error {
	var assignedAt int64
	if userID != "" {
		assignedAt = at.UnixMilli()
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE alert_instances SET assigned_to = ?, assigned_at = ? WHERE rule_id = ? AND labels_hash = ?`,
		userID, assignedAt, ruleID, labelsHash,
	)
	return err
}

// DeleteByRuleID removes all instances for a rule.
func (r *AlertStateRepository) DeleteByRuleID(ctx context.Context, ruleID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM alert_instances WHERE rule_id = ?`, ruleID)
	return err
}

// DeleteStaleForRule removes instances of a rule whose labels hash is not in
// keep — when a metric's label set shrinks between ticks (device class gone).
func (r *AlertStateRepository) DeleteStaleForRule(ctx context.Context, ruleID string, keep []string) error {
	if len(keep) == 0 {
		_, err := r.db.ExecContext(ctx, `DELETE FROM alert_instances WHERE rule_id = ?`, ruleID)
		return err
	}
	query := `DELETE FROM alert_instances WHERE rule_id = ? AND labels_hash NOT IN (`
	args := []interface{}{ruleID}
	for i, hash := range keep {
		if i > 0 {
			query += ","
		}
		query += "?"
		args = append(args, hash)
	}
	query += ")"
	_, err := r.db.ExecContext(ctx, query, args...)
	return err
}

func scanAlertInstance(scanner interface{ Scan(...any) error }) (*alert.Instance, error) {
	var inst alert.Instance
	var state, labelsJSON string
	var since, lastEvaluated, lastNotified, acknowledgedAt, assignedAt int64
	var labelsHash string
	err := scanner.Scan(&inst.RuleID, &labelsHash, &labelsJSON, &state, &since, &lastEvaluated, &inst.LastValue, &lastNotified, &acknowledgedAt, &inst.AcknowledgedBy, &inst.AssignedTo, &assignedAt)
	if err != nil {
		return nil, err
	}
	inst.State = alert.State(state)
	if labelsJSON != "" && labelsJSON != "{}" {
		_ = json.Unmarshal([]byte(labelsJSON), &inst.Labels)
	}
	inst.Since = time.UnixMilli(since)
	inst.LastEvaluated = time.UnixMilli(lastEvaluated)
	inst.LastNotifiedAt = time.UnixMilli(lastNotified)
	if acknowledgedAt > 0 {
		inst.AcknowledgedAt = time.UnixMilli(acknowledgedAt)
	}
	if assignedAt > 0 {
		inst.AssignedAt = time.UnixMilli(assignedAt)
	}
	return &inst, nil
}

// AlertHistoryRepository is the SQL persistence for transition events.
type AlertHistoryRepository struct {
	db *sql.DB
}

func NewAlertHistoryRepository(db *sql.DB) *AlertHistoryRepository {
	return &AlertHistoryRepository{db: db}
}

func (r *AlertHistoryRepository) Append(ctx context.Context, evt *alert.Event) error {
	labelsJSON, err := json.Marshal(evt.Labels)
	if err != nil {
		return err
	}
	if len(evt.Labels) == 0 {
		labelsJSON = []byte("{}")
	}
	_, err = r.db.ExecContext(ctx,
		"INSERT INTO alert_events (id, rule_id, from_state, to_state, value, labels, severity, reason, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		evt.ID, evt.RuleID, string(evt.FromState), string(evt.ToState), evt.Value,
		string(labelsJSON), string(evt.Severity.Effective()), evt.Reason, evt.CreatedAt,
	)
	return err
}

func (r *AlertHistoryRepository) ListByOrg(ctx context.Context, orgID, ruleID string, limit int) ([]*alert.Event, error) {
	return r.ListByOrgFiltered(ctx, orgID, alert.HistoryFilter{RuleID: ruleID, Limit: limit})
}

func (r *AlertHistoryRepository) ListByOrgFiltered(ctx context.Context, orgID string, filter alert.HistoryFilter) ([]*alert.Event, error) {
	if filter.Limit <= 0 {
		filter.Limit = 200
	}
	query, args := historyQuery(orgID, filter, false)
	query += " ORDER BY e.created_at DESC LIMIT ? OFFSET ?"
	args = append(args, filter.Limit, filter.Offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var events []*alert.Event
	for rows.Next() {
		var evt alert.Event
		var fromState, toState, labelsJSON, severity string
		if err := rows.Scan(&evt.ID, &evt.RuleID, &evt.RuleName, &fromState, &toState, &evt.Value, &labelsJSON, &severity, &evt.Reason, &evt.CreatedAt); err != nil {
			return nil, err
		}
		evt.FromState = alert.State(fromState)
		evt.ToState = alert.State(toState)
		evt.Severity = alert.Severity(severity).Effective()
		if labelsJSON != "" && labelsJSON != "{}" {
			if err := json.Unmarshal([]byte(labelsJSON), &evt.Labels); err != nil {
				return nil, err
			}
		}
		events = append(events, &evt)
	}
	return events, rows.Err()
}

func (r *AlertHistoryRepository) CountByOrgFiltered(ctx context.Context, orgID string, filter alert.HistoryFilter) (int, error) {
	query, args := historyQuery(orgID, filter, true)
	var total int
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

func historyQuery(orgID string, filter alert.HistoryFilter, count bool) (string, []interface{}) {
	selectClause := "SELECT e.id, e.rule_id, ar.name, e.from_state, e.to_state, e.value, e.labels, e.severity, e.reason, e.created_at"
	if count {
		selectClause = "SELECT COUNT(*)"
	}
	query := selectClause + `
FROM alert_events e
JOIN alert_rules ar ON ar.id = e.rule_id
WHERE ar.org_id = ?`
	args := []interface{}{orgID}
	if filter.RuleID != "" {
		query += " AND e.rule_id = ?"
		args = append(args, filter.RuleID)
	}
	if filter.FromState != "" {
		query += " AND e.from_state = ?"
		args = append(args, string(filter.FromState))
	}
	if filter.ToState != "" {
		query += " AND e.to_state = ?"
		args = append(args, string(filter.ToState))
	}
	if filter.Start > 0 {
		query += " AND e.created_at >= ?"
		args = append(args, filter.Start)
	}
	if filter.End > 0 {
		query += " AND e.created_at <= ?"
		args = append(args, filter.End)
	}
	return query, args
}
