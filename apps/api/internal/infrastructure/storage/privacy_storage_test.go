package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/privacy"
	_ "github.com/mattn/go-sqlite3"
)

func privacyTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(`
		CREATE TABLE user_settings (
			user_id TEXT PRIMARY KEY,
			preferences TEXT,
			risk_warn INTEGER NOT NULL DEFAULT 70,
			risk_crit INTEGER NOT NULL DEFAULT 85,
			thermal_warn INTEGER NOT NULL DEFAULT 45,
			thermal_crit INTEGER NOT NULL DEFAULT 50,
			buffer_warn INTEGER NOT NULL DEFAULT 30,
			buffer_crit INTEGER NOT NULL DEFAULT 15,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)`); err != nil {
		t.Fatalf("create user_settings: %v", err)
	}

	return db
}

func TestPrivacyRepositoryDefaultsWhenMissing(t *testing.T) {
	repo := NewPrivacyRepository(privacyTestDB(t))

	settings, err := repo.GetMember(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("GetMember returned %v", err)
	}
	if settings.DND.Timezone != "UTC" || len(settings.DND.Days) != 0 {
		t.Fatalf("settings were not normalised: %+v", settings)
	}
}

func TestPrivacyRepositorySavePreservesOtherPreferences(t *testing.T) {
	db := privacyTestDB(t)
	repo := NewPrivacyRepository(db)

	if _, err := db.Exec(`INSERT INTO user_settings (user_id, preferences, created_at, updated_at)
		VALUES (?, ?, 1, 1)`, "user-1", `{"theme":"dark","notifications":{"email":true}}`); err != nil {
		t.Fatalf("seed preferences: %v", err)
	}

	if err := repo.SaveMember(context.Background(), "user-1", privacy.Settings{
		HideIP: true,
		DND:    privacy.DND{Enabled: true, StartMinute: 60, EndMinute: 120, Timezone: "UTC"},
	}); err != nil {
		t.Fatalf("SaveMember returned %v", err)
	}

	var raw string
	if err := db.QueryRow(`SELECT preferences FROM user_settings WHERE user_id = ?`, "user-1").Scan(&raw); err != nil {
		t.Fatalf("read preferences: %v", err)
	}

	var preferences map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &preferences); err != nil {
		t.Fatalf("decode preferences: %v", err)
	}
	if _, ok := preferences["theme"]; !ok {
		t.Fatal("SaveMember dropped an unrelated preference")
	}
	if _, ok := preferences["notifications"]; !ok {
		t.Fatal("SaveMember dropped an unrelated preference")
	}

	var stored privacy.Settings
	if err := json.Unmarshal(preferences["privacy"], &stored); err != nil {
		t.Fatalf("decode privacy: %v", err)
	}
	if !stored.HideIP || !stored.DND.Enabled {
		t.Fatalf("stored privacy = %+v", stored)
	}
}

func TestPrivacyRepositoryGetMembersBatch(t *testing.T) {
	db := privacyTestDB(t)
	repo := NewPrivacyRepository(db)

	encoded, err := json.Marshal(map[string]privacy.Settings{
		"privacy": {HideLastSeen: true, DND: privacy.DND{Timezone: "UTC", Days: []int{}}},
	})
	if err != nil {
		t.Fatalf("encode preferences: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO user_settings (user_id, preferences, created_at, updated_at)
		VALUES (?, ?, 1, 1), (?, ?, 1, 1)`,
		"user-1", string(encoded), "user-2", `{"theme":"dark"}`); err != nil {
		t.Fatalf("seed preferences: %v", err)
	}

	settings, err := repo.GetMembers(context.Background(), []string{"user-1", "user-2", "user-3", "user-1", ""})
	if err != nil {
		t.Fatalf("GetMembers returned %v", err)
	}
	if !settings["user-1"].HideLastSeen {
		t.Fatalf("user-1 settings = %+v", settings["user-1"])
	}
	if settings["user-2"].HideLastSeen {
		t.Fatalf("user-2 settings = %+v", settings["user-2"])
	}
	if _, ok := settings["user-3"]; ok {
		t.Fatal("a missing row must not be returned")
	}
	if _, ok := settings[""]; ok {
		t.Fatal("an empty user id must be ignored")
	}
}

func TestPrivacyRepositoryRejectsInvalidPreferences(t *testing.T) {
	db := privacyTestDB(t)
	repo := NewPrivacyRepository(db)

	if _, err := db.Exec(`INSERT INTO user_settings (user_id, preferences, created_at, updated_at)
		VALUES (?, ?, 1, 1)`, "user-1", `not-json`); err != nil {
		t.Fatalf("seed preferences: %v", err)
	}

	if _, err := repo.GetMember(context.Background(), "user-1"); err == nil {
		t.Fatal("GetMember must reject invalid stored JSON")
	}
}

func TestPrivacyRepositoryAccessLog(t *testing.T) {
	db := privacyTestDB(t)
	if _, err := db.Exec(`CREATE TABLE privacy_access_events (
id TEXT PRIMARY KEY, org_id TEXT NOT NULL, subject_user_id TEXT NOT NULL,
actor_user_id TEXT NOT NULL, actor_email TEXT NOT NULL DEFAULT '',
action TEXT NOT NULL, resource_type TEXT NOT NULL DEFAULT '',
resource_id TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL)`); err != nil {
		t.Fatalf("create privacy_access_events: %v", err)
	}
	repo := NewPrivacyRepository(db)
	ctx := context.Background()

	if err := repo.RecordAccess(ctx, privacy.AccessEvent{
		OrgID: "org-1", SubjectUserID: "user-1", ActorUserID: "admin-1",
		ActorEmail: "admin@example.test", Action: privacy.AccessViewProfile,
		ResourceType: "member", ResourceID: "member-1",
	}); err != nil {
		t.Fatalf("RecordAccess returned %v", err)
	}
	if err := repo.RecordAccess(ctx, privacy.AccessEvent{
		OrgID: "org-1", SubjectUserID: "user-2", ActorUserID: "admin-1",
		Action: privacy.AccessViewDevice,
	}); err != nil {
		t.Fatalf("RecordAccess returned %v", err)
	}

	events, err := repo.ListAccess(ctx, "org-1", "user-1", 10)
	if err != nil {
		t.Fatalf("ListAccess returned %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	event := events[0]
	if event.ActorUserID != "admin-1" || event.ActorEmail != "admin@example.test" ||
		event.Action != privacy.AccessViewProfile || event.ResourceID != "member-1" {
		t.Fatalf("event = %+v", event)
	}
}
