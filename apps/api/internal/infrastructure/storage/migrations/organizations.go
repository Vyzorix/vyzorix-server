// Code in this file owns the organisations, members, invitations and instance authority schema.
//
// Adding a table or column to this domain means appending a step to
// groupOrganizations below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
)

// createOrganizationsTable creates the organizations table.
func createOrganizationsTable(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS organizations (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			created_by TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			deleted_at INTEGER,
			is_active INTEGER NOT NULL DEFAULT 1,
			max_members INTEGER NOT NULL DEFAULT 2,
			FOREIGN KEY (created_by) REFERENCES users(id),
			UNIQUE(created_by, name)
		)
	`)
	if err != nil {
		return err
	}

	// Create index for looking up organizations by creator.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_organizations_created_by ON organizations(created_by)
	`)

	return err
}

// createOrganizationMembersTable creates the organization_members table.
func createOrganizationMembersTable(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS organization_members (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			role TEXT NOT NULL CHECK (role IN ('super_admin', 'admin', 'operator', 'viewer')),
			invited_by TEXT,
			joined_at INTEGER NOT NULL,
			removed_at INTEGER,
			status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'removed')),
			UNIQUE(organization_id, user_id),
			FOREIGN KEY (organization_id) REFERENCES organizations(id),
			FOREIGN KEY (user_id) REFERENCES users(id),
			FOREIGN KEY (invited_by) REFERENCES users(id)
		)
	`)
	if err != nil {
		return err
	}

	// Create indexes for efficient lookups.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_org_members_operator ON organization_members(user_id)
	`)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_org_members_org ON organization_members(organization_id)
	`)

	return err
}

// createInvitationsTable creates the invitations table.
func createInvitationsTable(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS invitations (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			email TEXT NOT NULL,
			role TEXT NOT NULL CHECK (role IN ('admin', 'operator', 'viewer')),
			status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'expired')),
			token TEXT NOT NULL UNIQUE,
			inviter_notes TEXT,
			invitee_notes TEXT,
			invited_by TEXT NOT NULL,
			invited_at INTEGER NOT NULL,
			responded_at INTEGER,
			responder_id TEXT,
			expires_at INTEGER NOT NULL,
			FOREIGN KEY (organization_id) REFERENCES organizations(id),
			FOREIGN KEY (invited_by) REFERENCES users(id),
			FOREIGN KEY (responder_id) REFERENCES users(id)
		)
	`)
	if err != nil {
		return err
	}

	// Create indexes for efficient lookups.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_invitations_token ON invitations(token)
	`)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_invitations_email ON invitations(email)
	`)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_invitations_org_status ON invitations(organization_id, status)
	`)

	return err
}

// addOrganizationIDToDevices adds organization_id column to devices table.
func addOrganizationIDToDevices(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		ALTER TABLE devices ADD COLUMN organization_id TEXT
	`)
	if err != nil {
		// Column may already exist (SQLite ignores duplicate column additions).
		if !isColumnExistsError(err) {
			return err
		}
	}
	return nil
}

// addOrganizationIDToSessions adds organization_id column to sessions table.
func addOrganizationIDToSessions(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		ALTER TABLE auth_sessions ADD COLUMN organization_id TEXT
	`)
	if err != nil {
		// Column may already exist (SQLite ignores duplicate column additions).
		if !isColumnExistsError(err) {
			return err
		}
	}
	return nil
}

// addOrganizationIDToAPIKeys adds organization_id column to api_keys table.
func addOrganizationIDToAPIKeys(tx *sql.Tx) error {
	// Note: api_keys table might be named differently, check for api_clients.
	// First check if api_keys table exists.
	var tableName string
	err := tx.QueryRowContext(context.Background(), `
		SELECT name FROM sqlite_master WHERE type='table' AND name IN ('api_keys', 'api_clients')
	`).Scan(&tableName)

	if errors.Is(err, sql.ErrNoRows) {
		// Table doesn't exist yet, nothing to migrate.
		return nil
	}
	if err != nil {
		return err
	}

	// Use the actual table name found.
	actualTableName := "api_clients" // default.
	if tableName != "" {
		actualTableName = tableName
	}

	query := `ALTER TABLE ` + actualTableName + ` ADD COLUMN organization_id TEXT`
	_, err = tx.ExecContext(context.Background(), query)
	if err != nil {
		// Column may already exist (SQLite ignores duplicate column additions).
		if !isColumnExistsError(err) {
			return err
		}
	}
	return nil
}

type memberColInfo struct {
	name    string
	typ     string
	dflt    sql.NullString
	notnull int
	pk      int
}

// memberColumnType renders a column's type, widening the status CHECK to admit
// `suspended` and preserving NOT NULL for every other column.
func memberColumnType(ci memberColInfo) string {
	if strings.EqualFold(ci.name, "status") {
		return "TEXT NOT NULL CHECK (status IN ('active', 'suspended', 'removed'))"
	}
	if ci.notnull == 1 {
		return ci.typ + " NOT NULL"
	}
	return ci.typ
}

func hasMemberColumn(cols []memberColInfo, name string) bool {
	for _, ci := range cols {
		if strings.EqualFold(ci.name, name) {
			return true
		}
	}
	return false
}

// inspectMemberColumns reads the organization_members schema and reports whether
// the status CHECK still excludes `suspended`.
func inspectMemberColumns(tx *sql.Tx) ([]memberColInfo, bool, error) {
	ctx := context.Background()

	rows, err := tx.QueryContext(ctx, "PRAGMA table_info(organization_members)")
	if err != nil {
		return nil, false, err
	}
	var cols []memberColInfo
	func() {
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var ci memberColInfo
			var cid int
			if scanErr := rows.Scan(&cid, &ci.name, &ci.typ, &ci.notnull, &ci.dflt, &ci.pk); scanErr != nil {
				err = scanErr
				return
			}
			cols = append(cols, ci)
		}
		if err = rows.Err(); err != nil {
			return
		}
	}()
	if err != nil {
		return nil, false, err
	}
	if len(cols) == 0 {
		return nil, false, nil
	}

	var ddl string
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(sql, '') FROM sqlite_master WHERE type='table' AND name='organization_members'`,
	).Scan(&ddl); err != nil {
		return nil, false, err
	}

	needsRebuild := !strings.Contains(ddl, "'suspended'") || !hasMemberColumn(cols, "suspended_at")

	return cols, needsRebuild, nil
}

func backfillOrganizationSettingsOptions(tx *sql.Tx) error {
	for _, col := range organization.LegacyPreferenceColumns {
		rows, err := readLegacyOptionColumn(tx, col.Column)
		if err != nil {
			return err
		}

		if err := insertBackfilledOptions(tx, col.Key, rows); err != nil {
			return err
		}
	}

	return nil
}

// backfillRow is one legacy value waiting to be written as an option row.
type backfillRow struct {
	orgID string
	value string
}

func insertBackfilledOptions(tx *sql.Tx, key string, batch []backfillRow) error {
	now := time.Now().Unix()

	for _, r := range batch {
		encoded, err := json.Marshal(r.value)
		if err != nil {
			return err
		}

		// ON CONFLICT DO NOTHING: a row already in the new table wins, so a
		// re-run cannot clobber a value changed since the backfill.
		if _, err := tx.ExecContext(context.Background(), `
			INSERT INTO organization_settings_option (organization_id, key, value, updated_by, updated_at)
			VALUES (?, ?, ?, '', ?)
			ON CONFLICT (organization_id, key) DO NOTHING
		`, r.orgID, key, string(encoded), now); err != nil {
			return err
		}
	}

	return nil
}

// readLegacyOptionColumn returns the non-empty values of one legacy column.
// The column name comes from the fixed list in the domain package, never from
// user input.
func readLegacyOptionColumn(tx *sql.Tx, column string) ([]backfillRow, error) {
	query := `SELECT organization_id, ` + column + ` FROM organization_settings WHERE ` + column + ` <> ''`
	rows, err := tx.QueryContext(context.Background(), query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []backfillRow

	for rows.Next() {
		var r backfillRow
		if err := rows.Scan(&r.orgID, &r.value); err != nil {
			return nil, err
		}

		out = append(out, r)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return out, nil
}

// migrateOrganizations creates the organizations, organization_members, and invitations tables.
// This migration implements the multi-tenant organization model where:.
// - Users are global identities (email, password, OAuth).
// - Organizations are tenants that own resources.
// - Memberships link users to organizations with scoped roles.
// - Invitations manage the join request flow.
func migrateOrganizations(tx *sql.Tx) error {
	// Create organizations table.
	if err := createOrganizationsTable(tx); err != nil {
		return err
	}

	// Create organization_members table.
	if err := createOrganizationMembersTable(tx); err != nil {
		return err
	}

	// Create invitations table.
	if err := createInvitationsTable(tx); err != nil {
		return err
	}

	// Add organization_id to devices table.
	if err := addOrganizationIDToDevices(tx); err != nil {
		return err
	}

	// Add organization_id to sessions table.
	if err := addOrganizationIDToSessions(tx); err != nil {
		return err
	}

	// Add organization_id to api_keys table.
	if err := addOrganizationIDToAPIKeys(tx); err != nil {
		return err
	}

	return nil
}

// migrateOrganizationSettings creates the organization_settings table.
func migrateOrganizationSettings(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS organization_settings (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL UNIQUE,
			timezone TEXT NOT NULL DEFAULT 'UTC',
			date_format TEXT NOT NULL DEFAULT 'YYYY-MM-DD',
			alert_cooldown_minutes INTEGER NOT NULL DEFAULT 15,
			default_thresholds JSONB,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
		)
	`)
	if err != nil {
		return err
	}

	// Create index for efficient lookups.
	_, err = tx.ExecContext(context.Background(), `
		CREATE INDEX IF NOT EXISTS idx_org_settings_org ON organization_settings(organization_id)
	`)

	return err
}

// migrateDeviceGroups creates the device-group (team) tables. Devices are
// partitioned into groups within an org; a member of a group can access the
// group's devices (Issue 5: teams / device groups).
func migrateDeviceGroups(tx *sql.Tx) error {
	ctx := context.Background()

	stmts := []string{
		`CREATE TABLE IF NOT EXISTS device_groups (
			id         TEXT PRIMARY KEY,
			org_id     TEXT NOT NULL,
			name       TEXT NOT NULL,
			created_at INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS device_group_members (
			group_id     TEXT NOT NULL,
			user_id  TEXT NOT NULL,
			created_at   DATETIME NOT NULL,
			PRIMARY KEY (group_id, user_id)
		)`,
		`CREATE TABLE IF NOT EXISTS device_group_devices (
			group_id   TEXT NOT NULL,
			device_id  TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			PRIMARY KEY (group_id, device_id)
		)`,
	}
	for _, q := range stmts {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}

	ndx := []string{
		`CREATE INDEX IF NOT EXISTS idx_device_groups_org ON device_groups(org_id)`,
		`CREATE INDEX IF NOT EXISTS idx_dgm_group ON device_group_members(group_id)`,
		`CREATE INDEX IF NOT EXISTS idx_dgm_operator ON device_group_members(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_dgd_group ON device_group_devices(group_id)`,
		`CREATE INDEX IF NOT EXISTS idx_dgd_device ON device_group_devices(device_id)`,
	}
	for _, q := range ndx {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

// migrateAddInstanceRole adds the user's deployment-wide role: the third grant
// store, alongside the implicit personal grants and the org membership.
//
// It is deliberately not folded into the org role ladder. An instance admin is
// not an admin of every organisation — making it the top of that ladder would
// assert exactly that, and one flag would silently grant every tenant's
// telemetry. Authority across organisations is a separate axis.
//
// Existing rows default to 'none' (no instance authority), so the migration
// grants no one new power. A fresh database already creates the column (the
// CREATE TABLE in the users migration was updated), so the ALTER is a no-op
// there and the duplicate-column error is tolerated, as in the other
// add-column migrations.
func migrateAddInstanceRole(tx *sql.Tx) error {
	_, err := tx.ExecContext(
		context.Background(),
		`ALTER TABLE users ADD COLUMN instance_role TEXT NOT NULL DEFAULT 'none'`,
	)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	return nil
}

// migrateMemberSuspendedStatus makes `suspended` a storable membership state.
//
// The table was created (039) with `CHECK (status IN ('active','removed'))`, but
// the domain has carried a `suspended` lifecycle since then: SuspendMember
// transitions to it and MemberStorage.Update writes it. On any backend that
// enforces the constraint the UPDATE fails, so suspending a member 500s. The
// `suspended_at` timestamp the domain sets was never persisted at all.
//
// SQLite cannot widen a CHECK in place, so the table is rebuilt: shadow copy
// with the widened constraint and the new column, copy, drop, rename. The copy
// uses the live column set from PRAGMA table_info so it is resilient to columns
// added by later migrations. Idempotent: it skips when the constraint is already
// widened.
func migrateMemberSuspendedStatus(tx *sql.Tx) error {
	ctx := context.Background()

	_, _ = tx.ExecContext(ctx, "DROP TABLE IF EXISTS _organization_members_new")

	cols, needsRebuild, err := inspectMemberColumns(tx)
	if err != nil {
		return err
	}
	if !needsRebuild {
		return nil
	}

	var def strings.Builder
	def.WriteString("CREATE TABLE _organization_members_new (")
	for i, ci := range cols {
		if i > 0 {
			def.WriteString(", ")
		}
		def.WriteString(quoteIdent(ci.name))
		def.WriteString(" ")
		def.WriteString(memberColumnType(ci))
		if ci.dflt.Valid {
			def.WriteString(" DEFAULT ")
			def.WriteString(ci.dflt.String)
		}
		if ci.pk == 1 {
			def.WriteString(" PRIMARY KEY")
		}
	}
	if !hasMemberColumn(cols, "suspended_at") {
		def.WriteString(", \"suspended_at\" INTEGER")
	}
	def.WriteString(")")

	if _, err = tx.ExecContext(ctx, def.String()); err != nil {
		return err
	}

	names := make([]string, 0, len(cols))
	for _, ci := range cols {
		names = append(names, quoteIdent(ci.name))
	}
	colList := strings.Join(names, ", ")

	copyQuery := "INSERT INTO _organization_members_new (" + colList + ") SELECT " + colList + " FROM organization_members"
	if _, err = tx.ExecContext(ctx, copyQuery); err != nil {
		_, _ = tx.ExecContext(ctx, "DROP TABLE _organization_members_new")
		return err
	}

	if _, err = tx.ExecContext(ctx, "DROP TABLE organization_members"); err != nil {
		_, _ = tx.ExecContext(ctx, "DROP TABLE _organization_members_new")
		return err
	}
	if _, err = tx.ExecContext(ctx, "ALTER TABLE _organization_members_new RENAME TO organization_members"); err != nil {
		return err
	}

	for _, stmt := range []string{
		"CREATE INDEX IF NOT EXISTS idx_org_members_operator ON organization_members(user_id)",
		"CREATE INDEX IF NOT EXISTS idx_org_members_org ON organization_members(organization_id)",
	} {
		if _, execErr := tx.ExecContext(ctx, stmt); execErr != nil {
			continue
		}
	}

	return nil
}

// migrateInstanceGrants makes instance authority a first-class grant record.
//
// Until now the role lived in a single column on users: it could not say who granted it, when,
// why, or for how long. That is the difference between a flag and a grant, and it is what
// just-in-time elevation needs — an elevation that expires must be a row with an expiry, not
// a value someone has to remember to undo.
//
// The existing column is kept and kept authoritative for reading: it is backfilled into the
// table once, then maintained alongside. Dropping it would break every existing query for a
// benefit this change does not need.
//
// It also creates the two organisation settings tables, which are new and therefore need no
// ALTER path of their own: the per-option preference store (with the enforced flag) and the
// policy store. They are created here rather than in a new migration because no deployed
// database has them yet, so a fresh migration would only be another step to apply for nothing.
func migrateInstanceGrants(tx *sql.Tx) error {
	ctx := context.Background()

	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS instance_grants (
			id           TEXT PRIMARY KEY,
			user_id      TEXT NOT NULL,
			role         TEXT NOT NULL CHECK (role IN ('instance_admin', 'instance_viewer')),
			granted_by   TEXT,
			granted_at   INTEGER NOT NULL,
			expires_at   INTEGER,
			reason       TEXT,
			source       TEXT NOT NULL CHECK (source IN ('bootstrap', 'api', 'cli', 'jit')),
			revoked_at   INTEGER,
			revoked_by   TEXT,
			UNIQUE (user_id, role, granted_at)
		)`,
		// The effective-role read is "the live grant for this user", so the index carries the
		// user and the columns that decide liveness.
		`CREATE INDEX IF NOT EXISTS idx_instance_grants_user
			ON instance_grants(user_id, revoked_at, expires_at)`,
		// Expiry sweeps scan by time.
		`CREATE INDEX IF NOT EXISTS idx_instance_grants_expiry
			ON instance_grants(expires_at)`,
		// One row per preference the organisation has set. Not a JSON blob: a key
		// that was never set must be absent so the cascade can treat it as
		// "inherit". `enforced` marks the row binding, overriding every member's
		// personal value; it defaults to 0, a plain default.
		`CREATE TABLE IF NOT EXISTS organization_settings_option (
			organization_id TEXT NOT NULL,
			key             TEXT NOT NULL,
			value           TEXT NOT NULL,
			updated_by      TEXT,
			updated_at      INTEGER NOT NULL,
			enforced        INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (organization_id, key),
			FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_org_settings_option_org
			ON organization_settings_option(organization_id)`,
		// The organisation-level policy store: binding decisions no member can
		// inherit or override (kill-switches, membership, retention, notification
		// floor). Separate table because the vocabulary and the unset semantics
		// differ from a preference.
		`CREATE TABLE IF NOT EXISTS organization_policy (
			organization_id TEXT NOT NULL,
			key             TEXT NOT NULL,
			value           TEXT NOT NULL,
			updated_by      TEXT,
			updated_at      INTEGER NOT NULL,
			PRIMARY KEY (organization_id, key),
			FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_org_policy_org
			ON organization_policy(organization_id)`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil && !strings.Contains(err.Error(), "already exists") {
			return err
		}
	}

	// Backfill: every existing administrator becomes a grant record, attributed to bootstrap
	// because that is how the role got there.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO instance_grants (user_id, id, role, granted_at, source, reason)
		SELECT u.id, 'grant-bootstrap-' || u.id, u.instance_role, u.created_at,
		       'bootstrap', 'backfilled from users.instance_role'
		FROM users u
		WHERE u.instance_role IN ('instance_admin', 'instance_viewer')
		  AND NOT EXISTS (SELECT 1 FROM instance_grants g WHERE g.user_id = u.id)
	`); err != nil && !strings.Contains(err.Error(), "UNIQUE") {
		return err
	}

	// Copy the legacy fixed preference columns into the option table once, so a
	// deployed database keeps the defaults its members were already inheriting.
	return backfillOrganizationSettingsOptions(tx)
}

// migrateOrgMemberLastSeen gives each membership its own presence timestamp.
// Presence is per organisation: users.last_login_at is global and is also the
// security record of when an account signed in, so the presence retention sweep
// must not clear it. The backfill keeps the value members already displayed.
func migrateOrgMemberLastSeen(tx *sql.Tx) error {
	if _, err := tx.ExecContext(context.Background(),
		`ALTER TABLE organization_members ADD COLUMN last_seen_at INTEGER`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	_, err := tx.ExecContext(context.Background(), `
		UPDATE organization_members
		SET last_seen_at = (SELECT u.last_login_at FROM users u WHERE u.id = organization_members.user_id)
		WHERE last_seen_at IS NULL
		  AND EXISTS (SELECT 1 FROM users u WHERE u.id = organization_members.user_id AND u.last_login_at IS NOT NULL)
	`)

	return err
}

// groupOrganizations is the organisations, members, invitations and instance authority schema.
// migrateOrgMemberGuest marks a membership as a guest or contractor: a member
// with limited visibility, no member directory and no audit search. It is a flag
// on the membership, not a role, so the permission matrix is unchanged.
func migrateOrgMemberGuest(tx *sql.Tx) error {
	return addColumnIfMissing(tx, "organization_members", "guest",
		`ALTER TABLE organization_members ADD COLUMN guest INTEGER NOT NULL DEFAULT 0`)
}

// migrateOrgMemberGuestPreviousRole remembers the role a member held before they
// became a guest, so leaving guest mode restores it instead of silently demoting
// an administrator to viewer.
func migrateOrgMemberGuestPreviousRole(tx *sql.Tx) error {
	return addColumnIfMissing(tx, "organization_members", "guest_previous_role",
		`ALTER TABLE organization_members ADD COLUMN guest_previous_role TEXT NOT NULL DEFAULT ''`)
}

// migrateOrgMemberGuestRole promotes the guest flag to a role. The role drives the
// permission defaults, which a boolean column cannot; the flag stays for older
// readers.
func migrateOrgMemberGuestRole(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(),
		`UPDATE organization_members SET role = 'guest' WHERE guest = 1 AND role <> 'guest'`)

	return err
}

var groupOrganizations = Group{
	Name: "organizations",
	Steps: []Step{
		{ID: "org_member_guest_previous_role", Apply: migrateOrgMemberGuestPreviousRole},
		{ID: "create_organizations_tables", Seq: 39, Apply: migrateOrganizations},
		{ID: "create_organization_settings_table", Seq: 40, Apply: migrateOrganizationSettings},
		{ID: "create_device_groups_tables", Seq: 61, Apply: migrateDeviceGroups},
		{ID: "add_instance_role", Seq: 86, Apply: migrateAddInstanceRole},
		{ID: "member_suspended_status", Seq: 99, Apply: migrateMemberSuspendedStatus},
		{ID: "instance_grants", Seq: 106, Apply: migrateInstanceGrants},
		{ID: "org_member_last_seen", Apply: migrateOrgMemberLastSeen},
		{ID: "org_member_guest", Apply: migrateOrgMemberGuest},
		{ID: "org_member_guest_role", Apply: migrateOrgMemberGuestRole},
	},
}
