package storage

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// openRetentionTestDB applies every migration, so the tables under test are the
// real ones rather than a hand-written fixture that could drift.
func openRetentionTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	for _, m := range migrations {
		applyTx(t, db, m)
	}

	return db
}

// TestRetentionDeletesAreScopedToOrganization is R3 at the SQL level: deleting
// one organisation's aged rows must leave the other organisation's rows alone.
func TestRetentionDeletesAreScopedToOrganization(t *testing.T) {
	db := openRetentionTestDB(t)
	defer db.Close()

	ctx := context.Background()
	old := time.Now().AddDate(0, 0, -100).UnixMilli()
	recent := time.Now().AddDate(0, 0, -1).UnixMilli()

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	exec(`INSERT INTO users (id, email, password_hash, name, email_verified, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
		"u-1", "u1@test.local", "h", "U1", 1, old, old)
	for _, org := range []string{"org-1", "org-2"} {
		exec(`INSERT INTO organizations (id, name, created_by, created_at, updated_at) VALUES (?,?,?,?,?)`,
			org, org, "u-1", old, old)
	}
	for _, d := range []struct{ id, org string }{{"dev-1", "org-1"}, {"dev-2", "org-2"}} {
		exec(`INSERT INTO devices (id, firebase_install_id, registered_at, last_seen, created_at, updated_at, organization_id)
		      VALUES (?,?,?,?,?,?,?)`, d.id, "fi-"+d.id, old, old, old, old, d.org)
		exec(`INSERT INTO telemetry (id, device_id, received_at) VALUES (?,?,?)`, "tel-old-"+d.id, d.id, old)
		exec(`INSERT INTO telemetry (id, device_id, received_at) VALUES (?,?,?)`, "tel-new-"+d.id, d.id, recent)
		exec(`INSERT INTO device_logs (id, device_id, event_type, timestamp) VALUES (?,?,?,?)`, "log-old-"+d.id, d.id, "event", old)
		exec(`INSERT INTO audit_logs (id, action, created_at, org_id) VALUES (?,?,?,?)`, "aud-old-"+d.org, "test", old, d.org)
		exec(`INSERT INTO audit_logs (id, action, created_at, org_id) VALUES (?,?,?,?)`, "aud-new-"+d.org, "test", recent, d.org)
	}

	repo := NewRetentionRepository(db)
	cutoff := time.Now().AddDate(0, 0, -30)

	if _, err := repo.DeleteTelemetryBefore(ctx, "org-1", cutoff); err != nil {
		t.Fatalf("delete telemetry: %v", err)
	}
	if _, err := repo.DeleteDeviceLogsBefore(ctx, "org-1", cutoff); err != nil {
		t.Fatalf("delete device logs: %v", err)
	}
	if _, err := repo.DeleteAuditLogsBefore(ctx, "org-1", cutoff); err != nil {
		t.Fatalf("delete audit: %v", err)
	}

	count := func(q string, args ...any) int {
		var n int
		if err := db.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		return n
	}

	// org-1's old rows are gone; its recent rows and all of org-2's remain.
	if n := count(`SELECT COUNT(*) FROM telemetry WHERE id = 'tel-old-dev-1'`); n != 0 {
		t.Error("org-1 old telemetry should have been deleted")
	}
	if n := count(`SELECT COUNT(*) FROM telemetry WHERE id = 'tel-new-dev-1'`); n != 1 {
		t.Error("org-1 recent telemetry must be kept")
	}
	if n := count(`SELECT COUNT(*) FROM telemetry WHERE id = 'tel-old-dev-2'`); n != 1 {
		t.Error("org-2 old telemetry must NOT be deleted by org-1's run")
	}
	if n := count(`SELECT COUNT(*) FROM device_logs WHERE id = 'log-old-dev-2'`); n != 1 {
		t.Error("org-2 old device logs must NOT be deleted by org-1's run")
	}
	if n := count(`SELECT COUNT(*) FROM audit_logs WHERE id = 'aud-old-org-2'`); n != 1 {
		t.Error("org-2 old audit rows must NOT be deleted by org-1's run")
	}
	if n := count(`SELECT COUNT(*) FROM audit_logs WHERE id = 'aud-old-org-1'`); n != 0 {
		t.Error("org-1 old audit rows should have been deleted")
	}
}

// TestRetentionLeavesUnattributedAuditRows proves the NULL-org rows written
// before attribution existed are not swept: guessing an owner could delete
// another tenant's trail.
func TestRetentionLeavesUnattributedAuditRows(t *testing.T) {
	db := openRetentionTestDB(t)
	defer db.Close()

	ctx := context.Background()
	old := time.Now().AddDate(0, 0, -100).UnixMilli()

	if _, err := db.ExecContext(ctx,
		`INSERT INTO audit_logs (id, action, created_at) VALUES (?,?,?)`, "aud-null", "test", old); err != nil {
		t.Fatalf("seed: %v", err)
	}

	repo := NewRetentionRepository(db)
	if _, err := repo.DeleteAuditLogsBefore(ctx, "org-1", time.Now().AddDate(0, 0, -30)); err != nil {
		t.Fatalf("delete: %v", err)
	}

	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE id = 'aud-null'`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 1 {
		t.Error("a row with no organisation must not be deleted by any organisation's run")
	}
}

// TestRedactAuditBeforeClearsPIIAndKeepsTheEvent is A4 at the SQL level: aged
// entries lose their PII, keep their event, and another tenant is untouched.
func TestRedactAuditBeforeClearsPIIAndKeepsTheEvent(t *testing.T) {
	db := openRetentionTestDB(t)
	defer db.Close()

	ctx := context.Background()
	old := time.Now().AddDate(0, 0, -100).UnixMilli()
	recent := time.Now().AddDate(0, 0, -1).UnixMilli()

	for _, row := range []struct {
		id, org, action string
		at              int64
	}{
		{"aud-old-1", "org-1", "member_role_changed", old},
		{"aud-new-1", "org-1", "member_role_changed", recent},
		{"aud-old-2", "org-2", "member_role_changed", old},
	} {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO audit_logs (id, action, created_at, org_id, ip_address, user_agent, actor_email)
			VALUES (?,?,?,?,?,?,?)`,
			row.id, row.action, row.at, row.org, "203.0.113.9", "agent/1", "actor@example.test"); err != nil {
			t.Fatalf("seed audit row: %v", err)
		}
	}

	repo := NewRetentionRepository(db)
	n, err := repo.RedactAuditBefore(ctx, "org-1", time.Now().AddDate(0, 0, -30))
	if err != nil {
		t.Fatalf("RedactAuditBefore: %v", err)
	}
	if n != 1 {
		t.Fatalf("redacted %d rows, want 1", n)
	}

	var ip, agent, email, action string
	if err := db.QueryRowContext(ctx, `
		SELECT COALESCE(ip_address,''), COALESCE(user_agent,''), COALESCE(actor_email,''), action
		FROM audit_logs WHERE id = 'aud-old-1'`).Scan(&ip, &agent, &email, &action); err != nil {
		t.Fatalf("read redacted row: %v", err)
	}
	if ip != "" || agent != "" || email != "" {
		t.Fatalf("PII survived redaction: ip=%q agent=%q email=%q", ip, agent, email)
	}
	if action != "member_role_changed" {
		t.Fatalf("the event was lost: action=%q", action)
	}

	// The recent row keeps its PII.
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(actor_email,'') FROM audit_logs WHERE id = 'aud-new-1'`).Scan(&email); err != nil {
		t.Fatalf("read recent row: %v", err)
	}
	if email == "" {
		t.Fatal("a row inside the window must keep its PII")
	}

	// Another tenant is untouched.
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(actor_email,'') FROM audit_logs WHERE id = 'aud-old-2'`).Scan(&email); err != nil {
		t.Fatalf("read other tenant row: %v", err)
	}
	if email == "" {
		t.Fatal("redaction crossed the tenant boundary")
	}
}

// TestClearLocationBeforeClearsThePayload is the retention half of the location
// rule: the typed columns are not the only copy. The stored payload is the
// device's original frame, so an aged row must lose it too.
func TestClearLocationBeforeClearsThePayload(t *testing.T) {
	db := openRetentionTestDB(t)
	defer db.Close()

	ctx := context.Background()
	old := time.Now().AddDate(0, 0, -100).UnixMilli()
	recent := time.Now().AddDate(0, 0, -1).UnixMilli()
	payload := `{"latitude":52.5,"wifiSsid":"home-net","ipAddresses":"203.0.113.9"}`

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	exec(`INSERT INTO users (id, email, password_hash, name, email_verified, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
		"u-1", "u1@test.local", "h", "U1", 1, old, old)
	for _, org := range []string{"org-1", "org-2"} {
		exec(`INSERT INTO organizations (id, name, created_by, created_at, updated_at) VALUES (?,?,?,?,?)`,
			org, org, "u-1", old, old)
	}
	for _, d := range []struct{ id, org string }{{"dev-1", "org-1"}, {"dev-2", "org-2"}} {
		exec(`INSERT INTO devices (id, firebase_install_id, registered_at, last_seen, created_at, updated_at, organization_id)
      VALUES (?,?,?,?,?,?,?)`, d.id, "fi-"+d.id, old, old, old, old, d.org)
		exec(`INSERT INTO telemetry (id, device_id, received_at, latitude, longitude, wifi_ssid, ip_addresses, payload)
      VALUES (?,?,?,?,?,?,?,?)`, "tel-old-"+d.id, d.id, old, 52.5, 13.4, "home-net", "203.0.113.9", payload)
		exec(`INSERT INTO telemetry (id, device_id, received_at, latitude, longitude, wifi_ssid, ip_addresses, payload)
      VALUES (?,?,?,?,?,?,?,?)`, "tel-new-"+d.id, d.id, recent, 52.5, 13.4, "home-net", "203.0.113.9", payload)
	}

	repo := NewRetentionRepository(db)
	if _, err := repo.ClearLocationBefore(ctx, "org-1", time.Now().AddDate(0, 0, -30)); err != nil {
		t.Fatalf("ClearLocationBefore: %v", err)
	}

	var lat float64
	var ssid, ips, stored string
	if err := db.QueryRowContext(ctx,
		`SELECT latitude, COALESCE(wifi_ssid,''), COALESCE(ip_addresses,''), COALESCE(payload,'')
 FROM telemetry WHERE id = 'tel-old-dev-1'`).Scan(&lat, &ssid, &ips, &stored); err != nil {
		t.Fatalf("read aged row: %v", err)
	}
	if lat != 0 || ssid != "" || ips != "" || stored != "" {
		t.Fatalf("location survived retention: lat=%v ssid=%q ips=%q payload=%q", lat, ssid, ips, stored)
	}

	// A recent row and another tenant keep their data.
	for _, id := range []string{"tel-new-dev-1", "tel-old-dev-2"} {
		if err := db.QueryRowContext(ctx,
			`SELECT COALESCE(payload,'') FROM telemetry WHERE id = ?`, id).Scan(&stored); err != nil {
			t.Fatalf("read %s: %v", id, err)
		}
		if stored == "" {
			t.Fatalf("%s lost data it should keep", id)
		}
	}
}
