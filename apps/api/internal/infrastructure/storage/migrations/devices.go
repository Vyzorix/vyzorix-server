// Code in this file owns the device identity, lifecycle and secrets schema.
//
// Adding a table or column to this domain means appending a step to
// groupDevices below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type deviceColInfo struct {
	name    string
	typ     string
	dflt    sql.NullString
	notnull int
	pk      int
}

// inspectDeviceColumns reads the devices schema via PRAGMA table_info and reports.
// whether the command_secret column is currently NOT NULL.
func inspectDeviceColumns(tx *sql.Tx) ([]deviceColInfo, bool, error) {
	rows, err := tx.QueryContext(context.Background(), "PRAGMA table_info(devices)")
	if err != nil {
		return nil, false, err
	}
	var cols []deviceColInfo
	commandSecretNotNull := false
	func() {
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var ci deviceColInfo
			var cid int
			if scanErr := rows.Scan(&cid, &ci.name, &ci.typ, &ci.notnull, &ci.dflt, &ci.pk); scanErr != nil {
				err = scanErr
				return
			}
			cols = append(cols, ci)
			if strings.EqualFold(ci.name, "command_secret") && ci.notnull == 1 {
				commandSecretNotNull = true
			}
		}
		if err = rows.Err(); err != nil {
			return
		}
	}()
	if err != nil {
		return nil, false, err
	}
	return cols, commandSecretNotNull, nil
}

func migrateCreateDevices(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS devices (
			id TEXT PRIMARY KEY,
			firebase_install_id TEXT NOT NULL,
			fcm_token TEXT,
			app_version TEXT,
			device_class TEXT,
			online INTEGER NOT NULL DEFAULT 0,
			registered_at INTEGER NOT NULL,
			last_seen INTEGER NOT NULL,
			user_id TEXT,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)
	`)

	return err
}

func migrateAddDeviceSecretHash(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(), `ALTER TABLE devices ADD COLUMN command_secret_hash TEXT`)
	if err != nil {
		// Column may already exist (SQLite ignores duplicate column additions).
		if !isColumnExistsError(err) {
			return fmt.Errorf("failed to add command_secret_hash column: %w", err)
		}
	}
	return nil
}

// migrateAddDevicesColumns adds new columns to the devices table.
func migrateAddDevicesColumns(tx *sql.Tx) error {
	cols := []string{
		`ALTER TABLE devices ADD COLUMN device_name TEXT`,
		`ALTER TABLE devices ADD COLUMN manufacturer TEXT`,
		`ALTER TABLE devices ADD COLUMN os_version TEXT`,
		`ALTER TABLE devices ADD COLUMN security_patch TEXT`,
		`ALTER TABLE devices ADD COLUMN build_id TEXT`,
		`ALTER TABLE devices ADD COLUMN deregistered_at INTEGER`,
		`ALTER TABLE devices ADD COLUMN deletion_scheduled_at INTEGER`,
		`ALTER TABLE devices ADD COLUMN fcm_token_refreshed_at INTEGER`,
	}

	for _, col := range cols {
		if _, err := tx.ExecContext(context.Background(), col); err != nil {
			return err
		}
	}

	return nil
}

// migrateCommandSecretHash adds command_secret_hash column to inbox_requests.
// Stores only the hash of the command secret for security.
func migrateCommandSecretHash(tx *sql.Tx) error {
	// Check if column already exists.
	var exists int
	err := tx.QueryRowContext(context.Background(),
		"SELECT 1 FROM pragma_table_info('inbox_requests') WHERE name = 'command_secret_hash'").Scan(&exists)
	if err == nil {
		// Column already exists.
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	// Add command_secret_hash column.
	_, err = tx.ExecContext(context.Background(), `
		ALTER TABLE inbox_requests ADD COLUMN command_secret_hash TEXT
	`)
	if err != nil {
		return err
	}

	return nil
}

// migrateAddDeviceModelColumn adds the model column to the devices table.
//
// The domain Device entity, deviceColumns, and the INSERT/UPDATE statements in.
// device_storage.go all reference a `model` column, but no prior migration.
// (v1–v47) ever created it. On any freshly-migrated database the device SELECT.
// failed with "no such column: model". This migration reconciles the live.
// schema with the code for both the local SQLite and Turso libSQL backends.
//
// The migration is idempotent: it inspects PRAGMA table_info(devices) and only.
// issues the ALTER TABLE when the column is absent. This keeps it safe to.
// re-run and avoids "duplicate column name" errors on databases that already.
// carry the column (e.g. legacy local DBs created before the migration ledger.
// existed).
func migrateAddDeviceModelColumn(tx *sql.Tx) error {
	rows, err := tx.QueryContext(context.Background(), "PRAGMA table_info(devices)")
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	hasModel := false
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if scanErr := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); scanErr != nil {
			return scanErr
		}
		if strings.EqualFold(name, "model") {
			hasModel = true
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}

	if hasModel {
		return nil
	}

	_, err = tx.ExecContext(context.Background(), "ALTER TABLE devices ADD COLUMN model TEXT")
	return err
}

// migrateRelaxDeviceCommandSecretNull relaxes the NOT NULL constraint on.
// devices.command_secret.
//
// The devices table was originally created (migrateCreateDevices) with.
// `command_secret TEXT NOT NULL`, carrying the plaintext command secret. The.
// codebase has since migrated to storing only the hashed secret in.
// `command_secret_hash` (migration v44); DeviceRepository.Create never writes.
// `command_secret`. As a result every device creation failed with.
// "NOT NULL constraint failed: devices.command_secret" on any backend that.
// enforces the constraint.
//
// SQLite cannot ALTER a column's constraint in place, so this migration rebuilds.
// the table: it creates a shadow copy with `command_secret TEXT` (nullable),
// copies all rows, drops the original, and renames the copy back. It preserves.
// every other column and is idempotent — it detects whether the constraint is.
// already relaxed (column nullable) and skips the rebuild.
//
// The rebuild copies data with an explicit column list derived from.
// PRAGMA table_info so it is resilient to the exact column set present on the.
// live database (which may carry columns added by later migrations).
func migrateRelaxDeviceCommandSecretNull(tx *sql.Tx) error {
	_, _ = tx.ExecContext(context.Background(), "DROP TABLE IF EXISTS _devices_new")

	// Inspect the current devices schema.
	cols, commandSecretNotNull, err := inspectDeviceColumns(tx)
	if err != nil {
		return err
	}

	// Nothing to do if the column is already nullable (or absent).
	if !commandSecretNotNull {
		return nil
	}

	// Build the shadow table definition, mirroring every column but relaxing.
	// command_secret to nullable. Preserve types, defaults, and PK.
	var def strings.Builder
	def.WriteString("CREATE TABLE _devices_new (")
	for i, ci := range cols {
		if i > 0 {
			def.WriteString(", ")
		}
		def.WriteString(quoteIdent(ci.name))
		def.WriteString(" ")
		def.WriteString(ci.typ)
		if strings.EqualFold(ci.name, "command_secret") {
			// Drop the NOT NULL constraint for this column only.
		} else if ci.notnull == 1 {
			def.WriteString(" NOT NULL")
		}
		if ci.dflt.Valid {
			def.WriteString(" DEFAULT ")
			def.WriteString(ci.dflt.String)
		}
		if ci.pk == 1 {
			def.WriteString(" PRIMARY KEY")
		}
	}
	def.WriteString(")")

	if _, err = tx.ExecContext(context.Background(), def.String()); err != nil {
		return err
	}

	// Copy all data across, using the live column set.
	names := make([]string, 0, len(cols))
	for _, ci := range cols {
		names = append(names, quoteIdent(ci.name))
	}
	colList := strings.Join(names, ", ")

	copyQuery := "INSERT INTO _devices_new (" + colList + ") SELECT " + colList + " FROM devices"
	if _, err = tx.ExecContext(context.Background(), copyQuery); err != nil {
		_, _ = tx.ExecContext(context.Background(), "DROP TABLE _devices_new")
		return err
	}

	// Swap tables. Drop the old table and rename the shadow table into place.
	if _, err = tx.ExecContext(context.Background(), "DROP TABLE devices"); err != nil {
		_, _ = tx.ExecContext(context.Background(), "DROP TABLE _devices_new")
		return err
	}
	if _, err = tx.ExecContext(context.Background(), "ALTER TABLE _devices_new RENAME TO devices"); err != nil {
		return err
	}

	// Re-create the standard devices indexes (idempotent). These mirror the.
	// index definitions from earlier migrations so query plans remain optimal.
	indexStmts := []string{
		"CREATE INDEX IF NOT EXISTS idx_devices_user_id ON devices(user_id)",
		"CREATE INDEX IF NOT EXISTS idx_devices_organization_id ON devices(organization_id)",
		"CREATE INDEX IF NOT EXISTS idx_devices_firebase_install_id ON devices(firebase_install_id)",
	}
	for _, s := range indexStmts {
		if _, execErr := tx.ExecContext(context.Background(), s); execErr != nil {
			// Non-fatal: indexes are not required for correctness.
			continue
		}
	}

	return nil
}

// migrateAddDeviceTier adds the device tier column, so a device's state
// capability level is read from its record rather than asserted by a caller.
// The tier names device state
// (1 unrooted / 2 shell / 3 rooted) and resolution intersects on it, so an
// unrooted device can never be handed a rooted-only API.
//
// The default is 1 (unrooted), matching device.TierUnrooted. A row written before
// this migration is treated as the least privileged, never as advanced.
func migrateAddDeviceTier(tx *sql.Tx) error {
	_, err := tx.ExecContext(
		context.Background(),
		`ALTER TABLE devices ADD COLUMN tier INTEGER NOT NULL DEFAULT 1`,
	)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}

	return nil
}

// migrateAddDeviceIdentity adds the columns the keypair registration model needs.
//
// . The device generates its own signing keypair
// and sends only the public half, so nothing secret is ever transmitted — which is
// what removes the FCM delivery of the old command secret. `pairing_code` and
// `pairing_expires_at` carry the short code a user types to claim the device.
func migrateAddDeviceIdentity(tx *sql.Tx) error {
	statements := []string{
		`ALTER TABLE devices ADD COLUMN public_key TEXT`,
		`ALTER TABLE devices ADD COLUMN pairing_code TEXT`,
		`ALTER TABLE devices ADD COLUMN pairing_expires_at INTEGER`,
		// A claim looks the device up by code, so the column needs an index. It is
		// not unique: a code is cleared once claimed, and SQLite treats multiple
		// NULLs as distinct, so uniqueness would not hold anyway.
		`CREATE INDEX IF NOT EXISTS idx_devices_pairing_code ON devices(pairing_code)`,
	}

	for _, stmt := range statements {
		if _, err := tx.ExecContext(context.Background(), stmt); err != nil {
			// SQLite reports a duplicate column for a re-run, which is not an error.
			if strings.Contains(err.Error(), "duplicate column") {
				continue
			}
			return err
		}
	}

	return nil
}

// migrateDropCommandSecretHash removes the command secret columns.
//
// They held the HMAC key the old registration flow needed: the server minted a
// shared secret per device and had to deliver it, which it did over FCM — an
// unauthenticated channel. The keypair model replaced it (see
// ), so nothing reads or writes these columns and
// they are dropped rather than left to rot. A dropped column is also a stronger
// statement than an unused one: nothing can quietly start using it again.
//
// SQLite supports DROP COLUMN from 3.35. An older engine reports an error, which
// is caught and ignored: the column is harmless if it remains, and failing
// startup over an unused column would be worse than leaving it.
func migrateDropCommandSecretHash(tx *sql.Tx) error {
	statements := []string{
		// command_secret was the plaintext column the very first flow used;
		// command_secret_hash superseded it, and the keypair model superseded both.
		`ALTER TABLE devices DROP COLUMN command_secret`,
		`ALTER TABLE devices DROP COLUMN command_secret_hash`,
		`ALTER TABLE inbox_requests DROP COLUMN command_secret_hash`,
	}

	for _, stmt := range statements {
		if _, err := tx.ExecContext(context.Background(), stmt); err != nil {
			// No such column, or an engine too old to drop one. Neither is fatal.
			if strings.Contains(err.Error(), "no such column") ||
				strings.Contains(err.Error(), "syntax error") {
				continue
			}

			return err
		}
	}

	return nil
}

// migrateAddDeviceFacts adds the columns the enriched enroll payload carries, so a
// device's hardware and build are recorded at registration rather than inferred.
//
// The device already collected apiLevel, ABIs, RAM and storage at enroll, but the
// request dropped them and the server had nowhere to put them; security_patch and
// build_id existed as columns but were never written. This reconciles the record
// with what the device reports, so the user sees the whole picture — model,
// build, patch level, capacity — when they claim it.
//
// Every column is nullable/zero-defaulted: a device that omits a fact (an older
// build, or a platform that does not expose one) must still enroll, and a row
// written before this migration reads as zero rather than failing.
func migrateAddDeviceFacts(tx *sql.Tx) error {
	statements := []string{
		`ALTER TABLE devices ADD COLUMN build_id TEXT`,
		`ALTER TABLE devices ADD COLUMN api_level INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE devices ADD COLUMN supported_abis TEXT`,
		`ALTER TABLE devices ADD COLUMN ram_bytes INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE devices ADD COLUMN storage_bytes INTEGER NOT NULL DEFAULT 0`,
	}

	for _, stmt := range statements {
		if _, err := tx.ExecContext(context.Background(), stmt); err != nil {
			// SQLite reports a duplicate column for a re-run, which is not an error.
			// security_patch and build_id may already exist from migration 027.
			if strings.Contains(err.Error(), "duplicate column") {
				continue
			}

			return err
		}
	}

	return nil
}

// migrateAddDeviceReportedState records what a device says it is actually running.
//
// Until now the only record of "what is running" was `device_deploy_configs.applied_at`,
// written from a `device_ready` frame — and that frame was recorded as applied even
// when the device refused the config, so the console showed a deploy that had never
// landed. The device held the truth and never said it.
//
// The device now reports its state on every telemetry heartbeat, and these columns
// hold it so drift can be compared on read:
//
//	reported_config_version  the config version the device actually holds
//	reported_app_digests     app name → digest of the artifacts installed for it
//
// `reported_config_version` is nullable on purpose: NULL means "this device does not
// report state" (an older build), which is distinguishable from 0 ("reports holding
// no config"). The two must not be conflated — the first is unknown and must never
// render as healthy, the second is a real state.
//
// `reported_at` is the telemetry timestamp, so a stale report can be told from a
// fresh one: a device that reported drift an hour ago and has been silent since is
// not the same as one reporting it now.
func migrateAddDeviceReportedState(tx *sql.Tx) error {
	statements := []string{
		`ALTER TABLE devices ADD COLUMN reported_config_version INTEGER`,
		`ALTER TABLE devices ADD COLUMN reported_app_digests TEXT`,
		`ALTER TABLE devices ADD COLUMN reported_at INTEGER NOT NULL DEFAULT 0`,
	}

	for _, stmt := range statements {
		if _, err := tx.ExecContext(context.Background(), stmt); err != nil {
			// SQLite reports a duplicate column for a re-run, which is not an error.
			if strings.Contains(err.Error(), "duplicate column") {
				continue
			}

			return err
		}
	}

	return nil
}

// migrateDeviceTierShellAtTwo renumbers the stored tiers for the shell tier.
//
// The ladder used to be 1 unrooted, 2 rooted, 3 advanced. It is now 1 unrooted,
// 2 shell (wireless-debugging `adb shell`), 3 rooted: a capability users can
// actually reach sits between the two that existed, and "advanced" — which named
// the same thing as root — is gone. Every device that was 2 (rooted) or 3
// (advanced) is rooted under the new numbering, so no device loses capability.
// Idempotent: a second run leaves the rooted rows at 3.
func migrateDeviceTierShellAtTwo(tx *sql.Tx) error {
	_, err := tx.ExecContext(
		context.Background(),
		`UPDATE devices SET tier = 3 WHERE tier IN (2, 3)`,
	)

	return err
}

// migrateAddDevicePersonal marks a device as personal so non-owner members do
// not see it. The owner (devices.user_id) and admins still do.
func migrateAddDevicePersonal(tx *sql.Tx) error {
	_, err := tx.ExecContext(context.Background(),
		`ALTER TABLE devices ADD COLUMN personal INTEGER NOT NULL DEFAULT 0`)
	if err != nil && strings.Contains(err.Error(), "duplicate column") {
		return nil
	}

	return err
}

// migrateDeviceACL creates the per-device share list. A row lets one member see
// a personal device they do not own; the owner and admins never need a row.
// Foreign keys cascade so deleting a device or a user cannot leave a dangling
// grant that would outlive the thing it refers to.
func migrateDeviceACL(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS device_acl (
			device_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			created_by TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			PRIMARY KEY (device_id, user_id),
			FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE CASCADE,
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_device_acl_user ON device_acl(user_id)`,
	}

	for _, statement := range statements {
		if _, err := tx.ExecContext(context.Background(), statement); err != nil {
			return err
		}
	}

	return nil
}

// groupDevices is the device identity, lifecycle and secrets schema.
var groupDevices = Group{
	Name: "devices",
	Steps: []Step{
		{ID: "create_devices_table", Seq: 1, Apply: migrateCreateDevices},
		{ID: "add_device_secret_hash", Seq: 10, Apply: migrateAddDeviceSecretHash},
		{ID: "add_devices_columns", Seq: 27, Apply: migrateAddDevicesColumns},
		{ID: "add_command_secret_hash", Seq: 44, Apply: migrateCommandSecretHash},
		{ID: "add_devices_model_column", Seq: 48, Apply: migrateAddDeviceModelColumn},
		{ID: "relax_devices_command_secret_null", Seq: 49, Apply: migrateRelaxDeviceCommandSecretNull},
		{ID: "add_device_tier", Seq: 74, Apply: migrateAddDeviceTier},
		{ID: "add_device_identity", Seq: 75, Apply: migrateAddDeviceIdentity},
		{ID: "drop_command_secret_hash", Seq: 76, Apply: migrateDropCommandSecretHash},
		{ID: "add_device_facts", Seq: 77, Apply: migrateAddDeviceFacts},
		{ID: "add_device_reported_state", Seq: 84, Apply: migrateAddDeviceReportedState},
		{ID: "device_tier_shell_at_two", Seq: 109, Apply: migrateDeviceTierShellAtTwo},
		{ID: "add_device_personal", Apply: migrateAddDevicePersonal},
		{ID: "create_device_acl", Apply: migrateDeviceACL},
	},
}
