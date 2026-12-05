// Shared guards used by the migration groups: column checks, table
// rebuilds and duplicate-column detection.

package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// quoteIdent wraps an SQLite identifier in double quotes for safe use in DDL.
func quoteIdent(name string) string {
	return "\"" + strings.ReplaceAll(name, "\"", "\"\"") + "\""
}

func isDuplicateColumn(err error) bool {
	return err != nil && (contains(err.Error(), "duplicate column") || contains(err.Error(), "already exists"))
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || indexOf(s, substr) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// isColumnExistsError checks if the error is because the column already exists.
// SQLite silently ignores duplicate column additions.
func isColumnExistsError(err error) bool {
	if err == nil {
		return true // No error means success (column added or already exists).
	}
	// SQLite doesn't error on duplicate column - it just ignores it.
	return strings.Contains(err.Error(), "duplicate column")
}

// isDuplicateColumnErr returns true for SQLite's "duplicate column name" error,
// which is raised when ALTER TABLE ADD COLUMN targets an existing column.
func isDuplicateColumnErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "duplicate column")
}

// addColumnIfMissing applies alterSQL only when the column is absent, so
// the migration stays idempotent on partially-applied databases.
func addColumnIfMissing(tx *sql.Tx, table, column, alterSQL string) error {
	cols, err := tx.QueryContext(context.Background(), `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return err
	}
	defer func() { _ = cols.Close() }()
	for cols.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		scanErr := cols.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk)
		if scanErr != nil {
			return scanErr
		}
		if name == column {
			return nil
		}
	}
	if scanErr := cols.Err(); scanErr != nil {
		return scanErr
	}
	_, err = tx.ExecContext(context.Background(), alterSQL)
	return err
}

func tableExists(tx *sql.Tx, table string) (bool, error) {
	var name string
	err := tx.QueryRowContext(context.Background(),
		`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func rowCount(tx *sql.Tx, table string) (int, error) {
	var n int
	err := tx.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM "+table).Scan(&n)
	return n, err
}

func columnSet(tx *sql.Tx, table string) (map[string]bool, error) {
	set := make(map[string]bool)
	rows, err := tx.QueryContext(context.Background(), "PRAGMA table_info("+table+")")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		set[strings.ToLower(name)] = true
	}
	return set, rows.Err()
}

// tableHasColumns reports whether the given table has all want columns.
// Returns (true, nil, nil) when all present; (false, missing, nil) otherwise.
func tableHasColumns(tx *sql.Tx, table string, want []string) (bool, []string, error) {
	existing, err := columnSet(tx, table)
	if err != nil {
		return false, nil, err
	}
	var missing []string
	for _, c := range want {
		if !existing[strings.ToLower(c)] {
			missing = append(missing, c)
		}
	}
	return len(missing) == 0, missing, nil
}

func renameTableIfExists(ctx context.Context, tx *sql.Tx, oldName, newName string) error {
	var exists int
	err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, oldName).Scan(&exists)
	if err != nil {
		return fmt.Errorf("check table %s: %w", oldName, err)
	}
	if exists == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s RENAME TO %s", oldName, newName)); err != nil {
		return fmt.Errorf("rename table %s -> %s: %w", oldName, newName, err)
	}
	return nil
}

func renameColumnIfExists(ctx context.Context, tx *sql.Tx, table, oldCol, newCol string) error {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return nil // Table absent.
	}
	defer func() { _ = rows.Close() }()
	hasOld := false
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return fmt.Errorf("scan table_info(%s): %w", table, err)
		}
		if name == oldCol {
			hasOld = true
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !hasOld {
		return nil
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s RENAME COLUMN %s TO %s", table, oldCol, newCol)); err != nil {
		return fmt.Errorf("rename column %s.%s -> %s: %w", table, oldCol, newCol, err)
	}
	return nil
}
