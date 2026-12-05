// Code in this file owns the device deploy configs, app secrets and credentials schema.
//
// Adding a table or column to this domain means appending a step to
// groupDeviceDeploy below. Only a new domain needs a new file.

package migrations

import (
	"context"
	"database/sql"
	"strings"
)

// migrateCreateDeviceDeployConfig creates the per-device signed config store.
//
// One row per device and kind: `current` is what the device should run, and
// `last_good` is what last applied. Retention is two, enforced by the repository
// rather than by a constraint, because the demotion is a read-modify-write.
//
// The document is the signed vyzorix.v text, stored verbatim so a re-check sees
// the same bytes that were signed. It is not parsed into columns: the signature
// covers the text, and decomposing it would mean re-rendering it on read, which
// is the one thing that must not happen to a signed artefact.
func migrateCreateDeviceDeployConfig(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS device_deploy_configs (
			device_id  TEXT NOT NULL,
			kind       TEXT NOT NULL,
			version    INTEGER NOT NULL,
			document   TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			applied_at INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (device_id, kind)
		)`,
		// The device reports an applied version; the console reads held-vs-target,
		// so the lookup is by device.
		`CREATE INDEX IF NOT EXISTS idx_deploy_configs_device ON device_deploy_configs (device_id)`,
	}

	for _, stmt := range statements {
		if _, err := tx.ExecContext(context.Background(), stmt); err != nil {
			// SQLite reports "already exists" on a re-run, which is not an error.
			if strings.Contains(err.Error(), "already exists") {
				continue
			}

			return err
		}
	}

	return nil
}

// migrateCreateDeviceAppSecret creates the per-device secret store.
//
// The ciphertext column holds the value already wrapped to the device's public
// key (RSA-OAEP-SHA1). The server stores only that: a server compromise that
// reaches this table yields nothing for a device whose private key the attacker
// does not hold. There is deliberately no plaintext column and no
// column for the device's private key.
//
// The primary key is (device_id, app, key): a secret is scoped to one device,
// so the same key on two devices is two independent secrets.
func migrateCreateDeviceAppSecret(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS device_app_secrets (
			device_id  TEXT NOT NULL,
			app        TEXT NOT NULL,
			key        TEXT NOT NULL,
			ciphertext TEXT NOT NULL,
			generation INTEGER NOT NULL DEFAULT 1,
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (device_id, app, key)
		)`,
		// The device asks for one app's secrets, and compares the app's highest
		// generation to decide whether to re-fetch.
		`CREATE INDEX IF NOT EXISTS idx_app_secrets_device_app ON device_app_secrets (device_id, app)`,
	}

	for _, stmt := range statements {
		if _, err := tx.ExecContext(context.Background(), stmt); err != nil {
			if strings.Contains(err.Error(), "already exists") {
				continue
			}

			return err
		}
	}

	return nil
}

// migrateAddDeviceSecretKey adds the device's second public key: the
// PURPOSE_DECRYPT RSA key a secret is wrapped to.
//
// It is separate from `public_key`, which is the identity key — an EC P-256
// signing key whose public half is handed to the container. A secret must not
// rest on a key the whole system already knows, so the envelope uses its own key
// .
//
// Nullable: a device that enrolled before this migration, or one that does not
// support secrets, has no value, and setting a secret for it fails rather than
// wrapping to nothing.
func migrateAddDeviceSecretKey(tx *sql.Tx) error {
	statements := []string{
		`ALTER TABLE devices ADD COLUMN secret_public_key TEXT`,
	}

	for _, stmt := range statements {
		if _, err := tx.ExecContext(context.Background(), stmt); err != nil {
			if strings.Contains(err.Error(), "duplicate column") {
				continue
			}

			return err
		}
	}

	return nil
}

// migrateCreateDeployCredential creates the device-scoped deploy credential
// store.
//
// Only `token_hash` is stored. The plaintext credential exists once, at mint
// time, and is never written here or returned by any read, so a database copy
// does not yield a usable credential.
//
// `device_id` is a plain column, not a foreign key to `devices(id)`, to match the
// sibling deploy tables (078/079), which are also device-scoped without a FK.
func migrateCreateDeployCredential(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS device_deploy_credentials (
			id          TEXT NOT NULL PRIMARY KEY,
			org_id      TEXT NOT NULL,
			device_id   TEXT NOT NULL,
			name        TEXT NOT NULL,
			prefix      TEXT NOT NULL,
			token_hash  TEXT NOT NULL UNIQUE,
			created_by  TEXT NOT NULL,
			created_at  INTEGER NOT NULL,
			last_used_at INTEGER,
			revoked_at  INTEGER
		)`,
		// A credential is looked up by its hash and listed by its device; both are
		// indexed so neither path scans.
		`CREATE INDEX IF NOT EXISTS idx_deploy_credentials_device ON device_deploy_credentials (device_id)`,
	}

	for _, stmt := range statements {
		if _, err := tx.ExecContext(context.Background(), stmt); err != nil {
			if strings.Contains(err.Error(), "already exists") {
				continue
			}

			return err
		}
	}

	return nil
}

// groupDeviceDeploy is the device deploy configs, app secrets and credentials schema.
var groupDeviceDeploy = Group{
	Name: "device_deploy",
	Steps: []Step{
		{ID: "create_device_deploy_configs", Seq: 78, Apply: migrateCreateDeviceDeployConfig},
		{ID: "create_device_app_secrets", Seq: 79, Apply: migrateCreateDeviceAppSecret},
		{ID: "add_device_secret_key", Seq: 80, Apply: migrateAddDeviceSecretKey},
		{ID: "create_device_deploy_credentials", Seq: 81, Apply: migrateCreateDeployCredential},
	},
}
