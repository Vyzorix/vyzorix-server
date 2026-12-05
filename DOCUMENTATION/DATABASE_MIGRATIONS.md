# Database Migrations

Migrations run at startup. The server refuses to start if one fails.

The schema is **grouped by domain**, not spread across numbered files. Each
domain owns one file under `internal/infrastructure/storage/migrations/` and
declares the tables it owns there. Adding a table or column to an existing domain
means appending a step to that domain's `Group`; only a new domain needs a new
file.

As of December 2026 the chain has 118 steps across 30 groups (the highest is
`provider_connection_oauth`, seq 118).

## The shape of a step

```go
type Step struct {
    Apply func(*sql.Tx) error
    ID    string // stable identity recorded in schema_migrations
    Seq   int    // order; a new step may leave it at zero
}

type Group struct {
    Name  string
    Steps []Step
}
```

- **`ID` is the identity.** Renaming or reordering a step never re-applies it.
- **`Seq` is only ordering.** Steps sort by `Seq`; a step with `Seq == 0` runs
  after every existing step, in group then declaration order. `Groups` is
  alphabetical so ties are stable.
- **`Apply` gets a `*sql.Tx`, never a `*sql.DB`.** Everything a step does is one
  transaction.

## How they run

`migrations.Run(db)`:

1. Creates the ledger if it does not exist.
2. Converts a legacy ledger if `schema_migrations` still has the old
   `(version INTEGER PRIMARY KEY, applied_at)` shape.
3. Reads the applied set **by name**.
4. For each step not in the set: begin a transaction, run `Apply`, record
   `(name, seq, applied_at)`, commit.
5. If a step fails, its transaction rolls back and the server stops.

The ledger is:

```sql
CREATE TABLE schema_migrations (
    name       TEXT PRIMARY KEY,
    seq        INTEGER NOT NULL DEFAULT 0,
    applied_at INTEGER NOT NULL
)
```

### Why name-keyed

The old runner skipped every step at or below the highest recorded version, so a
single number described the applied set — including versions that no longer
exist as steps. The name-keyed ledger lets a step be renamed, merged into another
group, or given a new `Seq` without re-running it. `convertLegacyLedger` reads
the old maximum version and records the steps that existed at that version, so a
database built by the old runner keeps its applied set.

## Why transactions matter

Each step is atomic. The table-rebuild pattern does
`CREATE _new → INSERT INTO _new SELECT → DROP old → RENAME _new → recreate
indexes`. If the rename fails, the create and copy roll back and the database is
left exactly as it was. SQLite WAL mode supports transactional DDL, so `CREATE`,
`DROP` and `ALTER TABLE RENAME` all roll back.

Without this, a failed rebuild left a half-migrated schema; on restart the
migration re-ran against the leftovers and the database could not start.

## Shared guards

`migrations/shared.go` holds the helpers the groups use:

- `addColumnIfMissing(tx, table, column, alterSQL)` — checks `PRAGMA
  table_info` first, so a column addition is safe on a partially-applied
  database.
- `tableExists(tx, table)`.
- `isDuplicateColumnErr(err)` — SQLite's "duplicate column name".
- `quoteIdent(name)` — safe identifier quoting for DDL.

## The table-rebuild pattern

SQLite cannot change a column type or constraint in place. When a migration has
to, it:

1. Drops any leftover `_new` table from a previous failed run.
2. Creates `_new` with the desired schema.
3. Copies data (`INSERT INTO _new SELECT ... FROM old`).
4. Drops the old table.
5. Renames `_new` to the old name.
6. Recreates indexes.

All six steps are inside the step's transaction.

## Adding a migration

1. Find the group file for the domain (`alerting.go`, `auth.go`, `devices.go`,
   …) or create a new file with its own `Group` and add it to `Groups` in
   `registry.go`.
2. Append a `Step` with a stable `ID` and either the next `Seq` or `Seq: 0`.
3. Use `addColumnIfMissing` for column additions and the rebuild pattern for
   constraint changes.
4. Add the group to `Groups` if it is new.
5. Cover it with a storage test that applies the chain (`mig.Run(db)`) and reads
   the new shape back.

Never edit an applied step in place: deployed databases will not run it again.
Add a new step instead.
