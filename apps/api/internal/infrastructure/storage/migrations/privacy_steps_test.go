package migrations

import (
	"database/sql"
	"testing"
)

// TestCriticalOnlyColumnHasItsOwnStep pins the upgrade path. add_slack_notifications
// is already recorded as applied on deployed databases, so a column added to it
// would never be created there; the critical-only switch needs its own step.
func TestCriticalOnlyColumnHasItsOwnStep(t *testing.T) {
	if _, ok := ByID("add_notification_critical_only"); !ok {
		t.Fatal("add_notification_critical_only step is missing")
	}

	db := openLedgerTestDB(t)
	if _, err := db.Exec(`CREATE TABLE user_settings (user_id TEXT PRIMARY KEY)`); err != nil {
		t.Fatalf("create user_settings: %v", err)
	}

	// Applying it twice must be safe: the ALTER tolerates "duplicate column".
	for i := 0; i < 2; i++ {
		if err := applyStep(t, db, migrateAddNotificationCriticalOnly); err != nil {
			t.Fatalf("apply %d: %v", i, err)
		}
	}

	if !columnExists(t, db, "user_settings", "notify_critical_only") {
		t.Fatal("notify_critical_only was not created")
	}
}

// TestOrgMemberLastSeenStepAddsColumnAndKeepsLoginTime proves the presence column
// exists and that the backfill copies the sign-in time instead of moving it.
func TestOrgMemberLastSeenStepAddsColumnAndKeepsLoginTime(t *testing.T) {
	db := openLedgerTestDB(t)
	if _, err := db.Exec(`
CREATE TABLE users (id TEXT PRIMARY KEY, last_login_at INTEGER);
CREATE TABLE organization_members (id TEXT PRIMARY KEY, organization_id TEXT, user_id TEXT);
INSERT INTO users (id, last_login_at) VALUES ('user-1', 1700000000000);
INSERT INTO organization_members (id, organization_id, user_id) VALUES ('member-1', 'org-a', 'user-1');
`); err != nil {
		t.Fatalf("create schema: %v", err)
	}

	if err := applyStep(t, db, migrateOrgMemberLastSeen); err != nil {
		t.Fatalf("apply: %v", err)
	}

	var lastSeen sql.NullInt64
	if err := db.QueryRow(`SELECT last_seen_at FROM organization_members WHERE id = 'member-1'`).Scan(&lastSeen); err != nil {
		t.Fatalf("read last_seen_at: %v", err)
	}
	if !lastSeen.Valid || lastSeen.Int64 != 1700000000000 {
		t.Fatalf("last_seen_at = %+v, want the backfilled sign-in time", lastSeen)
	}

	var login sql.NullInt64
	if err := db.QueryRow(`SELECT last_login_at FROM users WHERE id = 'user-1'`).Scan(&login); err != nil {
		t.Fatalf("read last_login_at: %v", err)
	}
	if !login.Valid || login.Int64 != 1700000000000 {
		t.Fatalf("last_login_at = %+v, want it untouched", login)
	}
}

func applyStep(t *testing.T, db *sql.DB, apply func(*sql.Tx) error) error {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := apply(tx); err != nil {
		return err
	}

	return tx.Commit()
}

func columnExists(t *testing.T, db *sql.DB, table, column string) bool {
	t.Helper()
	rows, err := db.Query(`SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		t.Fatalf("pragma_table_info: %v", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if name == column {
			return true
		}
	}

	return false
}
