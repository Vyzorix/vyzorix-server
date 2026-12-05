// Code in this file owns the alerting, tags, quotas and contact points schema.
//
// Adding a table or column to this domain means appending a step to
// groupAlerting below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

func migrateAddTagsAndQuotas(tx *sql.Tx) error {
	ctx := context.Background()
	_, err := tx.ExecContext(ctx, `ALTER TABLE devices ADD COLUMN tags TEXT DEFAULT '[]'`)
	if err != nil && !isDuplicateColumn(err) {
		return err
	}
	_, err = tx.ExecContext(ctx, `ALTER TABLE organizations ADD COLUMN quotas TEXT DEFAULT '{}'`)
	if err != nil && !isDuplicateColumn(err) {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS server_locks (name TEXT PRIMARY KEY, holder TEXT NOT NULL, acquired_at INTEGER NOT NULL, expires_at INTEGER NOT NULL)`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `ALTER TABLE user_settings ADD COLUMN preferences TEXT DEFAULT '{}'`)
	if err != nil && !isDuplicateColumn(err) {
		return err
	}
	return nil
}

func migrateCreateAlerting(tx *sql.Tx) error {
	ctx := context.Background()
	_, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS alert_rules (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			name TEXT NOT NULL,
			metric TEXT NOT NULL,
			condition TEXT NOT NULL,
			threshold REAL NOT NULL,
			for_seconds INTEGER NOT NULL DEFAULT 0,
			enabled INTEGER NOT NULL DEFAULT 1,
			webhook_url TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_alert_rules_org ON alert_rules(org_id)`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS alert_instances (
			rule_id TEXT PRIMARY KEY REFERENCES alert_rules(id) ON DELETE CASCADE,
			state TEXT NOT NULL DEFAULT 'inactive',
			since INTEGER NOT NULL DEFAULT 0,
			last_evaluated INTEGER NOT NULL DEFAULT 0,
			last_value REAL NOT NULL DEFAULT 0
		)
	`)
	return err
}

func migrateAlertHistoryColumns(tx *sql.Tx) error {
	ctx := context.Background()
	_, err := tx.ExecContext(ctx, `ALTER TABLE alert_rules ADD COLUMN notify_interval_seconds INTEGER NOT NULL DEFAULT 0`)
	if err != nil && !isDuplicateColumn(err) {
		return err
	}
	_, err = tx.ExecContext(ctx, `ALTER TABLE alert_instances ADD COLUMN last_notified_at INTEGER NOT NULL DEFAULT 0`)
	if err != nil && !isDuplicateColumn(err) {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS alert_events (
			id TEXT PRIMARY KEY,
			rule_id TEXT NOT NULL,
			from_state TEXT NOT NULL,
			to_state TEXT NOT NULL,
			value REAL NOT NULL,
			created_at INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_alert_events_rule ON alert_events(rule_id, created_at DESC)`)
	return err
}

func migrateContactPoints(tx *sql.Tx) error {
	ctx := context.Background()
	_, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS contact_points (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			name TEXT NOT NULL,
			channel TEXT NOT NULL,
			config TEXT NOT NULL DEFAULT '{}',
			secret TEXT NOT NULL DEFAULT '',
			template_id TEXT NOT NULL DEFAULT '',
			enabled INTEGER NOT NULL DEFAULT 1,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_contact_points_org ON contact_points(org_id)`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS notification_deliveries (
			id TEXT PRIMARY KEY,
			contact_point_id TEXT NOT NULL,
			channel TEXT NOT NULL,
			status TEXT NOT NULL,
			error TEXT NOT NULL DEFAULT '',
			payload TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_notification_deliveries_cp ON notification_deliveries(contact_point_id, created_at DESC)`)
	return err
}

// migrateAlertLabelInstanceKeys rebuilds alert_instances with a composite
// (rule_id, labels_hash) primary key so one rule can track several labeled
// series, and adds the rule no-data/error handling policies. Existing
// instances keep their state with an empty labels hash.
func migrateAlertLabelInstanceKeys(tx *sql.Tx) error {
	ctx := context.Background()

	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS alert_instances_new (
			rule_id TEXT NOT NULL REFERENCES alert_rules(id) ON DELETE CASCADE,
			labels_hash TEXT NOT NULL DEFAULT '',
			labels TEXT NOT NULL DEFAULT '{}',
			state TEXT NOT NULL DEFAULT 'inactive',
			since INTEGER NOT NULL DEFAULT 0,
			last_evaluated INTEGER NOT NULL DEFAULT 0,
			last_value REAL NOT NULL DEFAULT 0,
			last_notified_at INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (rule_id, labels_hash)
		)
	`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO alert_instances_new (rule_id, labels_hash, labels, state, since, last_evaluated, last_value, last_notified_at)
		SELECT rule_id, '', '{}', state, since, last_evaluated, last_value,
			COALESCE(last_notified_at, 0)
		FROM alert_instances
	`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DROP TABLE alert_instances`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `ALTER TABLE alert_instances_new RENAME TO alert_instances`); err != nil {
		return err
	}
	if err := addColumnIfMissing(tx, "alert_rules", "on_no_data",
		`ALTER TABLE alert_rules ADD COLUMN on_no_data TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	return addColumnIfMissing(tx, "alert_rules", "on_error",
		`ALTER TABLE alert_rules ADD COLUMN on_error TEXT NOT NULL DEFAULT ''`)
}

// migrateAlertRoutingMetadata adds first-class routing metadata: severity,
// labels and annotations on rules, and the resolved labels/severity/reason on
// history events. Defaults keep existing rows valid (warning, empty metadata).
func migrateAlertRoutingMetadata(tx *sql.Tx) error {
	if err := addColumnIfMissing(tx, "alert_rules", "severity",
		`ALTER TABLE alert_rules ADD COLUMN severity TEXT NOT NULL DEFAULT 'warning'`); err != nil {
		return err
	}
	if err := addColumnIfMissing(tx, "alert_rules", "labels",
		`ALTER TABLE alert_rules ADD COLUMN labels TEXT NOT NULL DEFAULT '{}'`); err != nil {
		return err
	}
	if err := addColumnIfMissing(tx, "alert_rules", "annotations",
		`ALTER TABLE alert_rules ADD COLUMN annotations TEXT NOT NULL DEFAULT '{}'`); err != nil {
		return err
	}
	if err := addColumnIfMissing(tx, "alert_events", "labels",
		`ALTER TABLE alert_events ADD COLUMN labels TEXT NOT NULL DEFAULT '{}'`); err != nil {
		return err
	}
	if err := addColumnIfMissing(tx, "alert_events", "severity",
		`ALTER TABLE alert_events ADD COLUMN severity TEXT NOT NULL DEFAULT 'warning'`); err != nil {
		return err
	}
	return addColumnIfMissing(tx, "alert_events", "reason",
		`ALTER TABLE alert_events ADD COLUMN reason TEXT NOT NULL DEFAULT ''`)
}

// migrateNotificationPolicies creates the org-scoped routing policy table.
// Policies are ordered; the first enabled match wins. Destinations are stored
// as a JSON array of contact point IDs.
func migrateNotificationPolicies(tx *sql.Tx) error {
	ctx := context.Background()
	_, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS notification_policies (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			name TEXT NOT NULL,
			rule_id TEXT NOT NULL DEFAULT '',
			severities TEXT NOT NULL DEFAULT '[]',
			match_labels TEXT NOT NULL DEFAULT '{}',
			contact_point_ids TEXT NOT NULL DEFAULT '[]',
			sort_order INTEGER NOT NULL DEFAULT 0,
			enabled INTEGER NOT NULL DEFAULT 1,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_notification_policies_org ON notification_policies(org_id, sort_order)`)
	return err
}

// migrateAlertRuleGroupBy adds the rule-level fan-out selector. The empty
// default keeps the metric's existing grouping for every stored rule.
func migrateAlertRuleGroupBy(tx *sql.Tx) error {
	return addColumnIfMissing(tx, "alert_rules", "group_by",
		`ALTER TABLE alert_rules ADD COLUMN group_by TEXT NOT NULL DEFAULT ''`)
}

// migrateAlertAcknowledgeAndSilences adds instance acknowledgement and the
// silence table. A silence is a delivery suppression, not a state change.
func migrateAlertAcknowledgeAndSilences(tx *sql.Tx) error {
	if err := addColumnIfMissing(tx, "alert_instances", "acknowledged_at",
		`ALTER TABLE alert_instances ADD COLUMN acknowledged_at INTEGER NOT NULL DEFAULT 0`); err != nil {
		return err
	}
	if err := addColumnIfMissing(tx, "alert_instances", "acknowledged_by",
		`ALTER TABLE alert_instances ADD COLUMN acknowledged_by TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	ctx := context.Background()
	_, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS alert_silences (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			rule_id TEXT NOT NULL,
			labels_hash TEXT NOT NULL DEFAULT '',
			reason TEXT NOT NULL,
			created_by TEXT NOT NULL,
			starts_at INTEGER NOT NULL,
			ends_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL
		)
	`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_alert_silences_org ON alert_silences(org_id, ends_at)`)
	return err
}

// migrateAlertAssignment adds instance ownership so an operator can take an
// alert. It is separate from acknowledgement.
func migrateAlertAssignment(tx *sql.Tx) error {
	if err := addColumnIfMissing(tx, "alert_instances", "assigned_to",
		`ALTER TABLE alert_instances ADD COLUMN assigned_to TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	return addColumnIfMissing(tx, "alert_instances", "assigned_at",
		`ALTER TABLE alert_instances ADD COLUMN assigned_at INTEGER NOT NULL DEFAULT 0`)
}

// migrateAlertSLO adds the SLO rule kind and its target/window fields.
func migrateAlertSLO(tx *sql.Tx) error {
	columns := []struct {
		name string
		ddl  string
	}{
		{"kind", `ALTER TABLE alert_rules ADD COLUMN kind TEXT NOT NULL DEFAULT 'threshold'`},
		{"slo_target", `ALTER TABLE alert_rules ADD COLUMN slo_target REAL NOT NULL DEFAULT 0`},
		{"slo_window_seconds", `ALTER TABLE alert_rules ADD COLUMN slo_window_seconds INTEGER NOT NULL DEFAULT 0`},
		{"slo_short_window_seconds", `ALTER TABLE alert_rules ADD COLUMN slo_short_window_seconds INTEGER NOT NULL DEFAULT 0`},
		{"slo_long_window_seconds", `ALTER TABLE alert_rules ADD COLUMN slo_long_window_seconds INTEGER NOT NULL DEFAULT 0`},
	}
	for _, column := range columns {
		if err := addColumnIfMissing(tx, "alert_rules", column.name, column.ddl); err != nil {
			return err
		}
	}
	return nil
}

// migrateOnCallAndEscalation adds on-call schedules, escalation policies and
// the pending escalation-step queue. Routing policies gain an optional
// escalation policy reference.
func migrateOnCallAndEscalation(tx *sql.Tx) error {
	ctx := context.Background()
	statements := []string{
		`CREATE TABLE IF NOT EXISTS oncall_schedules (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			name TEXT NOT NULL,
			timezone TEXT NOT NULL DEFAULT '',
			shifts TEXT NOT NULL DEFAULT '[]',
			enabled INTEGER NOT NULL DEFAULT 1,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_oncall_schedules_org ON oncall_schedules(org_id)`,
		`CREATE TABLE IF NOT EXISTS escalation_policies (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			name TEXT NOT NULL,
			steps TEXT NOT NULL DEFAULT '[]',
			enabled INTEGER NOT NULL DEFAULT 1,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_escalation_policies_org ON escalation_policies(org_id)`,
		`CREATE TABLE IF NOT EXISTS alert_escalations (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			rule_id TEXT NOT NULL,
			labels_hash TEXT NOT NULL DEFAULT '',
			policy_id TEXT NOT NULL,
			step_index INTEGER NOT NULL,
			due_at INTEGER NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending',
			message TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_alert_escalations_due ON alert_escalations(status, due_at)`,
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return addColumnIfMissing(tx, "notification_policies", "escalation_policy_id",
		`ALTER TABLE notification_policies ADD COLUMN escalation_policy_id TEXT NOT NULL DEFAULT ''`)
}

// migrateProviderConnections adds per-member PagerDuty/Opsgenie links. The
// organisation owns the contact point; the member owns the credential.
func migrateProviderConnections(tx *sql.Tx) error {
	ctx := context.Background()
	_, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS provider_connections (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			provider TEXT NOT NULL,
			label TEXT NOT NULL DEFAULT '',
			secret TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			UNIQUE(org_id, user_id, provider)
		)
	`)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_provider_connections_org ON provider_connections(org_id, provider)`)
	return err
}

// migrateProviderOAuth links provider connections to an OAuth account. PagerDuty
// has no read-only way to verify a routing key, so the link carries the tokens,
// the account, and the service incidents are created against instead.
func migrateProviderOAuth(tx *sql.Tx) error {
	ctx := context.Background()
	columns := []struct{ name, ddl string }{
		{"auth_kind", `ALTER TABLE provider_connections ADD COLUMN auth_kind TEXT NOT NULL DEFAULT 'key'`},
		{"access_token", `ALTER TABLE provider_connections ADD COLUMN access_token TEXT NOT NULL DEFAULT ''`},
		{"refresh_token", `ALTER TABLE provider_connections ADD COLUMN refresh_token TEXT NOT NULL DEFAULT ''`},
		{"token_expires_at", `ALTER TABLE provider_connections ADD COLUMN token_expires_at INTEGER NOT NULL DEFAULT 0`},
		{"account_id", `ALTER TABLE provider_connections ADD COLUMN account_id TEXT NOT NULL DEFAULT ''`},
		{"account_name", `ALTER TABLE provider_connections ADD COLUMN account_name TEXT NOT NULL DEFAULT ''`},
		{"account_subdomain", `ALTER TABLE provider_connections ADD COLUMN account_subdomain TEXT NOT NULL DEFAULT ''`},
		{"user_email", `ALTER TABLE provider_connections ADD COLUMN user_email TEXT NOT NULL DEFAULT ''`},
		{"service_id", `ALTER TABLE provider_connections ADD COLUMN service_id TEXT NOT NULL DEFAULT ''`},
		{"service_name", `ALTER TABLE provider_connections ADD COLUMN service_name TEXT NOT NULL DEFAULT ''`},
	}
	for _, column := range columns {
		if _, err := tx.ExecContext(ctx, column.ddl); err != nil {
			return fmt.Errorf("add provider_connections.%s: %w", column.name, err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS provider_oauth_states (
			state TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			code_verifier TEXT NOT NULL,
			redirect_url TEXT NOT NULL,
			expires_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL
		)
	`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_provider_oauth_states_expires ON provider_oauth_states(expires_at)`); err != nil {
		return err
	}

	// The REST incidents API has no dedup key, so the mapping from an alert's
	// dedup key to the incident it created lives here for the resolve transition.
	_, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS pagerduty_incidents (
			org_id TEXT NOT NULL,
			dedup_key TEXT NOT NULL,
			incident_id TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			PRIMARY KEY (org_id, dedup_key)
		)
	`)
	return err
}

// groupAlerting is the alerting, tags, quotas and contact points schema.
var groupAlerting = Group{
	Name: "alerting",
	Steps: []Step{
		{ID: "add_tags_quotas_locks", Seq: 63, Apply: migrateAddTagsAndQuotas},
		{ID: "create_alerting_tables", Seq: 64, Apply: migrateCreateAlerting},
		{ID: "add_alert_history_columns", Seq: 65, Apply: migrateAlertHistoryColumns},
		{ID: "create_contact_points", Seq: 66, Apply: migrateContactPoints},
		{ID: "alert_label_instance_keys", Seq: 71, Apply: migrateAlertLabelInstanceKeys},
		{ID: "alert_routing_metadata", Seq: 110, Apply: migrateAlertRoutingMetadata},
		{ID: "create_notification_policies", Seq: 111, Apply: migrateNotificationPolicies},
		{ID: "alert_rule_group_by", Seq: 112, Apply: migrateAlertRuleGroupBy},
		{ID: "alert_acknowledge_and_silences", Seq: 113, Apply: migrateAlertAcknowledgeAndSilences},
		{ID: "alert_assignment", Seq: 114, Apply: migrateAlertAssignment},
		{ID: "alert_slo", Seq: 115, Apply: migrateAlertSLO},
		{ID: "oncall_escalation", Seq: 116, Apply: migrateOnCallAndEscalation},
		{ID: "provider_connections", Seq: 117, Apply: migrateProviderConnections},
		{ID: "provider_connection_oauth", Seq: 118, Apply: migrateProviderOAuth},
	},
}
