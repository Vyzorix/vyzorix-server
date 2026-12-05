package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
)

// OnCallScheduleRepository is the SQL persistence for on-call schedules.
type OnCallScheduleRepository struct {
	db *sql.DB
}

// NewOnCallScheduleRepository creates an OnCallScheduleRepository.
func NewOnCallScheduleRepository(db *sql.DB) *OnCallScheduleRepository {
	return &OnCallScheduleRepository{db: db}
}

// Save upserts a schedule.
func (r *OnCallScheduleRepository) Save(ctx context.Context, schedule *notification.OnCallSchedule) error {
	shifts, err := json.Marshal(schedule.Shifts)
	if err != nil {
		return err
	}
	enabled := 0
	if schedule.Enabled {
		enabled = 1
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO oncall_schedules (id, org_id, name, timezone, shifts, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			timezone = excluded.timezone,
			shifts = excluded.shifts,
			enabled = excluded.enabled,
			updated_at = excluded.updated_at
	`, schedule.ID, schedule.OrgID, schedule.Name, schedule.Timezone, string(shifts), enabled,
		schedule.CreatedAt.UnixMilli(), schedule.UpdatedAt.UnixMilli())
	return err
}

const onCallColumns = `id, org_id, name, timezone, shifts, enabled, created_at, updated_at`

func scanOnCall(scanner interface{ Scan(...any) error }) (*notification.OnCallSchedule, error) {
	var schedule notification.OnCallSchedule
	var shiftsJSON string
	var enabled int
	var createdAt, updatedAt int64
	if err := scanner.Scan(&schedule.ID, &schedule.OrgID, &schedule.Name, &schedule.Timezone,
		&shiftsJSON, &enabled, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	schedule.Enabled = enabled == 1
	schedule.CreatedAt = time.UnixMilli(createdAt)
	schedule.UpdatedAt = time.UnixMilli(updatedAt)
	if shiftsJSON != "" && shiftsJSON != "[]" {
		if err := json.Unmarshal([]byte(shiftsJSON), &schedule.Shifts); err != nil {
			return nil, err
		}
	}
	return &schedule, nil
}

// GetByID returns a schedule or notification.ErrOnCallNotFound.
func (r *OnCallScheduleRepository) GetByID(ctx context.Context, id string) (*notification.OnCallSchedule, error) {
	schedule, err := scanOnCall(r.db.QueryRowContext(ctx,
		`SELECT `+onCallColumns+` FROM oncall_schedules WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, notification.ErrOnCallNotFound
	}
	return schedule, err
}

// ListByOrg returns all schedules of an org.
func (r *OnCallScheduleRepository) ListByOrg(ctx context.Context, orgID string) ([]*notification.OnCallSchedule, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+onCallColumns+` FROM oncall_schedules WHERE org_id = ? ORDER BY name`, orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var schedules []*notification.OnCallSchedule
	for rows.Next() {
		schedule, err := scanOnCall(rows)
		if err != nil {
			return nil, err
		}
		schedules = append(schedules, schedule)
	}
	return schedules, rows.Err()
}

// Delete removes a schedule.
func (r *OnCallScheduleRepository) Delete(ctx context.Context, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM oncall_schedules WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// EscalationPolicyRepository is the SQL persistence for escalation policies.
type EscalationPolicyRepository struct {
	db *sql.DB
}

// NewEscalationPolicyRepository creates an EscalationPolicyRepository.
func NewEscalationPolicyRepository(db *sql.DB) *EscalationPolicyRepository {
	return &EscalationPolicyRepository{db: db}
}

// Save upserts an escalation policy.
func (r *EscalationPolicyRepository) Save(ctx context.Context, policy *notification.EscalationPolicy) error {
	steps, err := json.Marshal(policy.Steps)
	if err != nil {
		return err
	}
	enabled := 0
	if policy.Enabled {
		enabled = 1
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO escalation_policies (id, org_id, name, steps, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			steps = excluded.steps,
			enabled = excluded.enabled,
			updated_at = excluded.updated_at
	`, policy.ID, policy.OrgID, policy.Name, string(steps), enabled,
		policy.CreatedAt.UnixMilli(), policy.UpdatedAt.UnixMilli())
	return err
}

const escalationPolicyColumns = `id, org_id, name, steps, enabled, created_at, updated_at`

func scanEscalationPolicy(scanner interface{ Scan(...any) error }) (*notification.EscalationPolicy, error) {
	var policy notification.EscalationPolicy
	var stepsJSON string
	var enabled int
	var createdAt, updatedAt int64
	if err := scanner.Scan(&policy.ID, &policy.OrgID, &policy.Name, &stepsJSON, &enabled,
		&createdAt, &updatedAt); err != nil {
		return nil, err
	}
	policy.Enabled = enabled == 1
	policy.CreatedAt = time.UnixMilli(createdAt)
	policy.UpdatedAt = time.UnixMilli(updatedAt)
	if stepsJSON != "" && stepsJSON != "[]" {
		if err := json.Unmarshal([]byte(stepsJSON), &policy.Steps); err != nil {
			return nil, err
		}
	}
	return &policy, nil
}

// GetByID returns a policy or notification.ErrEscalationPolicyNotFound.
func (r *EscalationPolicyRepository) GetByID(ctx context.Context, id string) (*notification.EscalationPolicy, error) {
	policy, err := scanEscalationPolicy(r.db.QueryRowContext(ctx,
		`SELECT `+escalationPolicyColumns+` FROM escalation_policies WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, notification.ErrEscalationPolicyNotFound
	}
	return policy, err
}

// ListByOrg returns all escalation policies of an org.
func (r *EscalationPolicyRepository) ListByOrg(ctx context.Context, orgID string) ([]*notification.EscalationPolicy, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+escalationPolicyColumns+` FROM escalation_policies WHERE org_id = ? ORDER BY name`, orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var policies []*notification.EscalationPolicy
	for rows.Next() {
		policy, err := scanEscalationPolicy(rows)
		if err != nil {
			return nil, err
		}
		policies = append(policies, policy)
	}
	return policies, rows.Err()
}

// Delete removes an escalation policy.
func (r *EscalationPolicyRepository) Delete(ctx context.Context, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM escalation_policies WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// EscalationRunRepository is the SQL persistence for pending escalation steps.
type EscalationRunRepository struct {
	db *sql.DB
}

// NewEscalationRunRepository creates an EscalationRunRepository.
func NewEscalationRunRepository(db *sql.DB) *EscalationRunRepository {
	return &EscalationRunRepository{db: db}
}

// Save inserts a pending escalation step.
func (r *EscalationRunRepository) Save(ctx context.Context, run *notification.EscalationRun) error {
	message, err := json.Marshal(run.Message)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO alert_escalations (id, org_id, rule_id, labels_hash, policy_id, step_index, due_at, status, message, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, run.ID, run.OrgID, run.RuleID, run.LabelsHash, run.PolicyID, run.StepIndex,
		run.DueAt.UnixMilli(), "pending", string(message), run.CreatedAt.UnixMilli())
	return err
}

// Due returns pending steps whose due time has passed.
func (r *EscalationRunRepository) Due(ctx context.Context, now time.Time, limit int) ([]*notification.EscalationRun, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, org_id, rule_id, labels_hash, policy_id, step_index, due_at, status, message, created_at
		FROM alert_escalations
		WHERE status = 'pending' AND due_at <= ?
		ORDER BY due_at
		LIMIT ?
	`, now.UnixMilli(), limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var runs []*notification.EscalationRun
	for rows.Next() {
		var run notification.EscalationRun
		var dueAt, createdAt int64
		var messageJSON string
		if err := rows.Scan(&run.ID, &run.OrgID, &run.RuleID, &run.LabelsHash, &run.PolicyID,
			&run.StepIndex, &dueAt, &run.Status, &messageJSON, &createdAt); err != nil {
			return nil, err
		}
		run.DueAt = time.UnixMilli(dueAt)
		run.CreatedAt = time.UnixMilli(createdAt)
		if messageJSON != "" {
			if err := json.Unmarshal([]byte(messageJSON), &run.Message); err != nil {
				return nil, err
			}
		}
		runs = append(runs, &run)
	}
	return runs, rows.Err()
}

// MarkSent marks a step as sent.
func (r *EscalationRunRepository) MarkSent(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE alert_escalations SET status = 'sent' WHERE id = ?`, id)
	return err
}

// CancelForInstance cancels every pending step for an instance.
func (r *EscalationRunRepository) CancelForInstance(ctx context.Context, orgID, ruleID, labelsHash string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE alert_escalations SET status = 'cancelled'
		WHERE org_id = ? AND rule_id = ? AND labels_hash = ? AND status = 'pending'
	`, orgID, ruleID, labelsHash)
	return err
}
