package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	// CGO SQLite driver for local-file backend. Registered as "sqlite3".
	_ "github.com/mattn/go-sqlite3"

	// libSQL driver for the Turso (remote) backend (registered as "libsql").
	// Also provides NewEmbeddedReplicaConnector for local read replicas.
	libsql "github.com/tursodatabase/go-libsql"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/transaction"
)

// Backend identifies which storage backend a SQLite handle is bound to.
type Backend string

const (
	BackendSQLite Backend = "sqlite" // local file via mattn/go-sqlite3.
	BackendTurso  Backend = "turso"  // remote Turso libSQL over HTTP.
)

// Config holds storage configuration for either backend.
type Config struct {
	Path              string
	TursoURL          string
	TursoAuthToken    string
	Backend           Backend
	JournalMode       string
	ShardDatabaseDir  string
	ShardTokens       []string
	ShardURLs         []string
	MaxIdleConns      int
	RequestTimeout    time.Duration
	ConnMaxIdleTime   time.Duration
	CacheSize         int
	BusyTimeout       int
	MaxOpenConns      int
	HealthCheckPeriod time.Duration
	ConnMaxLifetime   time.Duration
	ForeignKeys       bool

	// Embedded replica settings (Turso backend only). When ReplicaDir is set, a
	// local read replica of each Turso database is kept under that directory and
	// exposed via SQLite.ReadDB for tolerant reads (telemetry, devices, settings).
	// Auth/session/writes stay on the primary.
	ReplicaDir          string
	ReplicaSyncInterval time.Duration
}

// DefaultConfig returns the default SQLite configuration for a local file path.
func DefaultConfig(dbPath string) *Config {
	return &Config{
		Backend:     BackendSQLite,
		Path:        dbPath,
		JournalMode: "WAL",
		CacheSize:   -2000, // 2GB cache.
		BusyTimeout: 5000,  // 5 seconds.
		ForeignKeys: true,
	}
}

// DefaultTursoConfig returns the default Turso (remote libSQL) configuration.
func DefaultTursoConfig(url, authToken string) *Config {
	return &Config{
		Backend:           BackendTurso,
		TursoURL:          url,
		TursoAuthToken:    authToken,
		MaxOpenConns:      16,
		MaxIdleConns:      16,
		ConnMaxLifetime:   30 * time.Minute,
		ConnMaxIdleTime:   5 * time.Minute,
		RequestTimeout:    15 * time.Second,
		HealthCheckPeriod: 30 * time.Second,
	}
}

// resolvedBackend auto-detects the backend when Backend is empty.
func (c *Config) resolvedBackend() Backend {
	if c.Backend != "" {
		return c.Backend
	}
	if c.TursoURL != "" {
		return BackendTurso
	}
	return BackendSQLite
}

// buildDSN builds the SQLite DSN from config.
func (c *Config) buildDSN() string {
	dsn := c.Path

	// Ensure directory exists.
	dir := filepath.Dir(c.Path)
	if dir != "" {
		_ = os.MkdirAll(dir, 0755)
	}

	// Add query parameters.
	params := "?_journal_mode=" + c.JournalMode
	params += "&_cache_size=" + fmt.Sprintf("%d", c.CacheSize)
	params += "&_busy_timeout=" + fmt.Sprintf("%d", c.BusyTimeout)
	params += "&_foreign_keys="

	if c.ForeignKeys {
		params += "1"
	} else {
		params += "0"
	}

	return dsn + params
}

// buildTursoDSN builds the libSQL connection string with the auth token appended.
// as a query parameter (the pure-Go driver reads it from the URL).
func (c *Config) buildTursoDSN() string {
	url := c.TursoURL
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}
	return url + sep + "authToken=" + c.TursoAuthToken
}

// SQLite provides the base database connection. Despite the legacy name, it is.
// backend-agnostic: the underlying *sql.DB may be a local sqlite3 file or a.
// remote Turso libSQL endpoint. The public surface (DB/Close/Ping/WithTx/.
// TxManager/Backend/Info) is identical for both backends.
type SQLite struct {
	db         *sql.DB
	readDB     *sql.DB // embedded replica for tolerant reads; nil when disabled
	cfg        *Config
	logger     *slog.Logger
	stopHealth chan struct{}
	backend    Backend
	stopped    atomic.Bool
}

// Open opens a database connection using the backend selected in cfg.
func Open(cfg *Config) (*SQLite, error) {
	return openWithLogger(cfg, nil)
}

// OpenWithLogger is like Open but wires a structured logger for health checks.
func OpenWithLogger(cfg *Config, log *slog.Logger) (*SQLite, error) {
	return openWithLogger(cfg, log)
}

func openWithLogger(cfg *Config, log *slog.Logger) (*SQLite, error) {
	if cfg == nil {
		return nil, errors.New("storage: nil config")
	}
	backend := cfg.resolvedBackend()

	var (
		db      *sql.DB
		readDB  *sql.DB
		dsn     string
		drvName string
		err     error
	)
	switch backend {
	case BackendTurso:
		if cfg.TursoURL == "" {
			return nil, errors.New("storage: turso backend requires TursoURL")
		}
		if cfg.TursoAuthToken == "" {
			return nil, errors.New("storage: turso backend requires TursoAuthToken")
		}
		drvName = "libsql"
		dsn = cfg.buildTursoDSN()
		db, err = sql.Open(drvName, dsn)
		if err != nil {
			return nil, fmt.Errorf("storage: failed to open turso connection: %w", err)
		}
		// Turso tolerates concurrent connections; pool is configured below.
	case BackendSQLite:
		drvName = "sqlite3"
		dsn = cfg.buildDSN()
		db, err = sql.Open(drvName, dsn)
		if err != nil {
			return nil, fmt.Errorf("storage: failed to open sqlite: %w", err)
		}
		// SQLite serializes writes; keep the single-writer invariant.
		cfg.MaxOpenConns = 1
		cfg.MaxIdleConns = 1
		cfg.ConnMaxLifetime = time.Hour
	default:
		return nil, fmt.Errorf("storage: unknown backend %q", backend)
	}

	applyPool(db, cfg, backend)

	// Verify connectivity before running migrations so a misconfigured Turso.
	// endpoint fails fast at boot with a clear cause.
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("storage: %s ping failed: %w", backend, err)
	}

	// Run migrations. The DDL is SQLite-compatible and applies to libSQL too,
	// so one migration registry serves both backends (no divergent Turso path).
	if err := runMigrations(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("storage: %s migrations failed: %w", backend, err)
	}

	// Open the embedded read replica after migrations so its initial sync sees
	// the migrated schema. Tolerant reads use this handle; auth/writes stay on
	// the primary. Non-fatal: a replica that cannot open (missing volume, sync
	// failure) falls back to the primary rather than taking the API down; Info()
	// reports whether the replica is live.
	if backend == BackendTurso {
		var replicaErr error
		readDB, replicaErr = openReplica(cfg)
		if replicaErr != nil {
			l := log
			if l == nil {
				l = slog.Default()
			}
			l.Warn("embedded replica unavailable; serving reads from primary", "error", replicaErr)
			readDB = nil
		}
	}

	if backend == BackendSQLite {
		restrictSQLiteFilePermissions(cfg.Path, nil)
	}

	s := &SQLite{
		db:         db,
		readDB:     readDB,
		backend:    backend,
		cfg:        cfg,
		logger:     log,
		stopHealth: make(chan struct{}),
	}

	// A background health check keeps the Turso pool warm and surfaces.
	// connectivity loss to /health without per-request pings.
	if backend == BackendTurso && cfg.HealthCheckPeriod > 0 {
		s.startHealthCheck()
	}

	return s, nil
}

// openReplica opens a local embedded replica of the Turso database when a
// replica directory is configured. Returns (nil, nil) when disabled.
func openReplica(cfg *Config) (*sql.DB, error) {
	if cfg == nil || cfg.ReplicaDir == "" {
		return nil, nil
	}
	if err := os.MkdirAll(cfg.ReplicaDir, 0o755); err != nil {
		return nil, fmt.Errorf("storage: create replica dir: %w", err)
	}
	path := replicaPath(cfg.ReplicaDir, cfg.TursoURL)
	conn, err := libsql.NewEmbeddedReplicaConnector(
		path,
		cfg.TursoURL,
		libsql.WithAuthToken(cfg.TursoAuthToken),
		libsql.WithSyncInterval(cfg.ReplicaSyncInterval),
	)
	if err != nil {
		return nil, fmt.Errorf("storage: embedded replica for %s: %w", redactTursoURL(cfg.TursoURL), err)
	}
	db := sql.OpenDB(conn)
	applyPool(db, cfg, BackendTurso)
	return db, nil
}

// replicaPath derives a stable per-database replica filename from the Turso URL.
func replicaPath(dir, tursoURL string) string {
	host := tursoURL
	if u, err := url.Parse(tursoURL); err == nil && u.Host != "" {
		host = u.Host
	}
	host = strings.NewReplacer(".", "_", ":", "_", "/", "_", "?", "_").Replace(host)
	return filepath.Join(dir, host+".db")
}

// restrictSQLiteFilePermissions chmods the SQLite database and its WAL/SHM
// sidecars to owner-only (0600).
//
// SQLite creates these files with the process umask, which is commonly 022 -
// giving a world-readable database. The file holds password hashes, session
// signing keys, API-key hashes and the full audit trail, so it must not be
// readable by other users on the host. Missing sidecars are not an error: WAL and
// SHM appear once the database is first written.
func restrictSQLiteFilePermissions(path string, logger *slog.Logger) {
	if path == "" {
		return
	}
	if logger == nil {
		logger = slog.Default()
	}

	// The configured path may carry DSN query parameters (e.g.
	// "/data/vyzorix.db?mode=rwc"); only the filesystem part can be chmodded.
	base := path
	if i := strings.IndexAny(base, "?"); i >= 0 {
		base = base[:i]
	}
	if base == "" {
		return
	}

	for _, candidate := range []string{base, base + "-wal", base + "-shm", base + "-journal"} {
		if _, err := os.Stat(candidate); err != nil {
			continue // Not created yet (or not a local file).
		}
		if err := os.Chmod(candidate, 0o600); err != nil {
			logger.Warn("failed to restrict database file permissions",
				"path", candidate, "err", err)
		}
	}
}

// applyPool configures connection-pool limits appropriate to the backend.
func applyPool(db *sql.DB, cfg *Config, backend Backend) {
	if backend == BackendTurso {
		if cfg.MaxOpenConns > 0 {
			db.SetMaxOpenConns(cfg.MaxOpenConns)
		}
		// Align idle to open: leaving idle < open closes connections under
		// variable load, causing churn and repeated TLS handshakes against Turso.
		idle := cfg.MaxIdleConns
		if idle < cfg.MaxOpenConns {
			idle = cfg.MaxOpenConns
		}
		if idle > 0 {
			db.SetMaxIdleConns(idle)
		}
		if cfg.ConnMaxLifetime > 0 {
			db.SetConnMaxLifetime(cfg.ConnMaxLifetime)
		}
		if cfg.ConnMaxIdleTime > 0 {
			db.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)
		}
		return
	}
	// SQLite: single-writer serial pool.
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetime)
}

// DB returns the underlying sql.DB.
func (s *SQLite) DB() *sql.DB {
	return s.db
}

// ReadDB returns the embedded-replica handle for tolerant reads (telemetry,
// device lists, settings), falling back to the primary when no replica is
// configured. Auth, sessions and all writes must use DB() (the primary).
func (s *SQLite) ReadDB() *sql.DB {
	if s.readDB != nil {
		return s.readDB
	}
	return s.db
}

// Backend reports which storage backend this handle is bound to.
func (s *SQLite) Backend() Backend {
	return s.backend
}

// Info returns human-readable backend metadata for /health and diagnostics.
// It deliberately omits the auth token.
func (s *SQLite) Info() map[string]any {
	info := map[string]any{
		"backend":  string(s.backend),
		"driver":   s.driverName(),
		"max_open": s.cfg.MaxOpenConns,
		"max_idle": s.cfg.MaxIdleConns,
	}
	if s.backend == BackendTurso {
		info["url"] = redactTursoURL(s.cfg.TursoURL)
		info["health_check"] = s.cfg.HealthCheckPeriod.String()
		info["replica"] = s.readDB != nil
	} else {
		info["path"] = s.cfg.Path
	}
	stats := s.db.Stats()
	info["pool"] = map[string]any{
		"open":             stats.OpenConnections,
		"in_use":           stats.InUse,
		"idle":             stats.Idle,
		"wait_count":       stats.WaitCount,
		"wait_duration_ms": stats.WaitDuration.Milliseconds(),
	}
	info["query_latency_ms"] = QueryLatencySnapshot()
	return info
}

func (s *SQLite) driverName() string {
	if s.backend == BackendTurso {
		return "libsql"
	}
	return "sqlite3"
}

// redactTursoURL strips any authToken query param so the URL is safe to log.
func redactTursoURL(raw string) string {
	if i := strings.Index(raw, "?"); i >= 0 {
		return raw[:i] + "?(redacted)"
	}
	return raw
}

// startHealthCheck runs a periodic ping against the remote backend.
func (s *SQLite) startHealthCheck() {
	if s.logger == nil {
		s.logger = slog.Default()
	}
	go func() {
		t := time.NewTicker(s.cfg.HealthCheckPeriod)
		defer t.Stop()
		for {
			select {
			case <-s.stopHealth:
				return
			case <-t.C:
				ctx, cancel := context.WithTimeout(context.Background(), s.cfg.RequestTimeout)
				if err := s.db.PingContext(ctx); err != nil {
					s.logger.Warn("turso health check failed",
						"backend", string(s.backend),
						"error", err)
				}
				cancel()
			}
		}
	}()
}

// Close closes the database connection and stops the health checker.
func (s *SQLite) Close() error {
	if s.stopHealth != nil && !s.stopped.Swap(true) {
		close(s.stopHealth)
	}
	if s.readDB != nil {
		_ = s.readDB.Close()
	}
	return s.db.Close()
}

// Ping checks if the database is reachable.
func (s *SQLite) Ping() error {
	return s.db.Ping()
}

// PingContext checks reachability with a deadline.
func (s *SQLite) PingContext(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// BeginTx starts a new transaction.
func (s *SQLite) BeginTx() (*sql.Tx, error) {
	return s.db.Begin()
}

// WithTx executes a function within a transaction.
// If the function returns an error, the transaction is rolled back.
// If the function succeeds, the transaction is committed.
func (s *SQLite) WithTx(ctx context.Context, fn func(ctx context.Context) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}

	// Attach transaction to context.
	txCtx := transaction.ContextWithTx(ctx, tx)

	// Execute function with transaction context.
	if err := fn(txCtx); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return fmt.Errorf("tx failed: %v, rollback failed: %w", err, rbErr)
		}
		return err
	}

	// Commit transaction.
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// TxManager returns a transaction.TXManager implementation.
func (s *SQLite) TxManager() transaction.TxManager {
	return s
}
