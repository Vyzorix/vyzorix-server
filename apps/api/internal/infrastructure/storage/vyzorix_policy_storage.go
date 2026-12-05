package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
)

// NotificationPolicyRepository is the SQL persistence for routing policies.
type NotificationPolicyRepository struct {
	db *sql.DB
}

// NewNotificationPolicyRepository creates a new NotificationPolicyRepository.
func NewNotificationPolicyRepository(db *sql.DB) *NotificationPolicyRepository {
	return &NotificationPolicyRepository{db: db}
}

// Save upserts a policy.
func (r *NotificationPolicyRepository) Save(ctx context.Context, policy *notification.Policy) error {
	severitiesJSON, err := json.Marshal(policy.Severities)
	if err != nil {
		return err
	}
	matchLabelsJSON, err := json.Marshal(policy.MatchLabels)
	if err != nil {
		return err
	}
	contactPointIDsJSON, err := json.Marshal(policy.ContactPointIDs)
	if err != nil {
		return err
	}
	if len(policy.Severities) == 0 {
		severitiesJSON = []byte("[]")
	}
	if len(policy.MatchLabels) == 0 {
		matchLabelsJSON = []byte("{}")
	}
	if len(policy.ContactPointIDs) == 0 {
		contactPointIDsJSON = []byte("[]")
	}

	enabled := 0
	if policy.Enabled {
		enabled = 1
	}
	query := `
		INSERT INTO notification_policies (id, org_id, name, rule_id, escalation_policy_id, severities, match_labels, contact_point_ids, sort_order, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			rule_id = excluded.rule_id,
			escalation_policy_id = excluded.escalation_policy_id,
			severities = excluded.severities,
			match_labels = excluded.match_labels,
			contact_point_ids = excluded.contact_point_ids,
			sort_order = excluded.sort_order,
			enabled = excluded.enabled,
			updated_at = excluded.updated_at
	`
	_, err = r.db.ExecContext(ctx, query,
		policy.ID, policy.OrgID, policy.Name, policy.RuleID, policy.EscalationPolicyID,
		string(severitiesJSON), string(matchLabelsJSON), string(contactPointIDsJSON),
		policy.Order, enabled, policy.CreatedAt.UnixMilli(), policy.UpdatedAt.UnixMilli(),
	)
	return err
}

const notificationPolicyColumns = `id, org_id, name, rule_id, escalation_policy_id, severities, match_labels, contact_point_ids, sort_order, enabled, created_at, updated_at`

func scanNotificationPolicy(scanner interface{ Scan(...any) error }) (*notification.Policy, error) {
	var policy notification.Policy
	var severitiesJSON, matchLabelsJSON, contactPointIDsJSON string
	var enabled int
	var createdAt, updatedAt int64
	err := scanner.Scan(
		&policy.ID, &policy.OrgID, &policy.Name, &policy.RuleID, &policy.EscalationPolicyID,
		&severitiesJSON, &matchLabelsJSON, &contactPointIDsJSON,
		&policy.Order, &enabled, &createdAt, &updatedAt,
	)
	if err != nil {
		return nil, err
	}
	policy.Enabled = enabled == 1
	policy.CreatedAt = time.UnixMilli(createdAt)
	policy.UpdatedAt = time.UnixMilli(updatedAt)
	if severitiesJSON != "" && severitiesJSON != "[]" {
		if err := json.Unmarshal([]byte(severitiesJSON), &policy.Severities); err != nil {
			return nil, err
		}
	}
	if matchLabelsJSON != "" && matchLabelsJSON != "{}" {
		if err := json.Unmarshal([]byte(matchLabelsJSON), &policy.MatchLabels); err != nil {
			return nil, err
		}
	}
	if contactPointIDsJSON != "" && contactPointIDsJSON != "[]" {
		if err := json.Unmarshal([]byte(contactPointIDsJSON), &policy.ContactPointIDs); err != nil {
			return nil, err
		}
	}
	return &policy, nil
}

// GetByID returns a policy or notification.ErrPolicyNotFound.
func (r *NotificationPolicyRepository) GetByID(ctx context.Context, id string) (*notification.Policy, error) {
	policy, err := scanNotificationPolicy(r.db.QueryRowContext(ctx,
		`SELECT `+notificationPolicyColumns+` FROM notification_policies WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, notification.ErrPolicyNotFound
	}
	return policy, err
}

// ListByOrg returns all policies of an org in routing order.
func (r *NotificationPolicyRepository) ListByOrg(ctx context.Context, orgID string) ([]*notification.Policy, error) {
	return r.list(ctx, orgID, false)
}

// ListEnabledByOrg returns the enabled policies of an org in routing order.
func (r *NotificationPolicyRepository) ListEnabledByOrg(ctx context.Context, orgID string) ([]*notification.Policy, error) {
	return r.list(ctx, orgID, true)
}

func (r *NotificationPolicyRepository) list(ctx context.Context, orgID string, enabledOnly bool) ([]*notification.Policy, error) {
	query := `SELECT ` + notificationPolicyColumns + ` FROM notification_policies WHERE org_id = ?`
	if enabledOnly {
		query += ` AND enabled = 1`
	}
	query += ` ORDER BY sort_order, created_at, name`

	rows, err := r.db.QueryContext(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var policies []*notification.Policy
	for rows.Next() {
		policy, err := scanNotificationPolicy(rows)
		if err != nil {
			return nil, err
		}
		policies = append(policies, policy)
	}
	return policies, rows.Err()
}

// Delete removes a policy.
func (r *NotificationPolicyRepository) Delete(ctx context.Context, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM notification_policies WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
