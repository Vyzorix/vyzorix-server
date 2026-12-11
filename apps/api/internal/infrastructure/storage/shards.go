package storage

import (
	"context"
	"database/sql"
	"fmt"
	"hash/crc32"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ShardSet is the set of database shards the server runs. Shard 0 holds the
// control plane; every shard holds the telemetry tables. Organisation data is
// routed by a stable hash of the organisation ID.
type ShardSet struct {
	pinned    map[string]int
	hot       map[string]bool
	healthErr map[int]error
	Shards    []*SQLite
	breakers  []*ShardBreaker
	Count     int
	mu        sync.RWMutex
	breakerMu sync.RWMutex
	healthMu  sync.RWMutex
	disabled  atomic.Bool
}

// HashShard returns the pure hash mapping for an organisation, ignoring any
// override and the sharding-enabled flag. Backfill uses it to seed
// org_shard_map with the same mapping the router would compute.
func (s *ShardSet) HashShard(orgID string) int {
	if s == nil || s.Count <= 1 || orgID == "" {
		return 0
	}
	return int(crc32.ChecksumIEEE([]byte(orgID)) % uint32(s.Count))
}

// ShardForOrg returns the shard index for an organisation. An empty org (a
// pending device or a test) maps to shard 0.
func (s *ShardSet) ShardForOrg(orgID string) int {
	if s == nil || s.Count <= 1 || orgID == "" || s.disabled.Load() {
		return 0
	}

	s.mu.RLock()
	if id, ok := s.pinned[orgID]; ok {
		s.mu.RUnlock()
		return id
	}
	hot := s.hot[orgID]
	s.mu.RUnlock()

	if hot {
		return 0
	}

	return int(crc32.ChecksumIEEE([]byte(orgID)) % uint32(s.Count))
}

// ShardForDevice routes one device. A hot organisation (shard_id = -1 in
// org_shard_map) spreads its devices by device hash; every other organisation
// uses the org shard.
func (s *ShardSet) ShardForDevice(orgID, deviceID string) int {
	if s == nil || s.Count <= 1 || orgID == "" || s.disabled.Load() {
		return 0
	}
	if s.IsHotOrg(orgID) {
		if deviceID == "" {
			return 0
		}
		return int(crc32.ChecksumIEEE([]byte(deviceID)) % uint32(s.Count))
	}

	return s.ShardForOrg(orgID)
}

// IsHotOrg reports whether the organisation is configured to split by device.
func (s *ShardSet) IsHotOrg(orgID string) bool {
	if s == nil || s.disabled.Load() {
		return false
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.hot[orgID]
}

// SetShardingEnabled turns hash routing on or off. With sharding disabled every
// sample and read goes to shard 0, which is the rollback path in the rollout
// plan; batching and rollups are unchanged.
func (s *ShardSet) SetShardingEnabled(enabled bool) {
	if s == nil {
		return
	}
	s.disabled.Store(!enabled)
}

// LoadOverrides loads org_shard_map from the control shard. A shard_id of -1
// means "hot: split by device hash"; 0..Count-1 pins the organisation.
func (s *ShardSet) LoadOverrides(ctx context.Context) error {
	if s == nil || len(s.Shards) == 0 {
		return nil
	}

	rows, err := s.Shards[0].DB().QueryContext(ctx, `SELECT org_id, shard_id FROM org_shard_map`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	pinned := map[string]int{}
	hot := map[string]bool{}

	for rows.Next() {
		var orgID string
		var shardID int
		if scanErr := rows.Scan(&orgID, &shardID); scanErr != nil {
			return scanErr
		}
		if shardID < 0 {
			hot[orgID] = true
		} else if shardID < s.Count {
			pinned[orgID] = shardID
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	s.pinned = pinned
	s.hot = hot
	s.mu.Unlock()

	return nil
}

// SetOverride persists and applies an override for one organisation. shardID
// -1 makes the organisation hot (split by device hash).
func (s *ShardSet) SetOverride(ctx context.Context, orgID string, shardID int, reason string) error {
	if s == nil || orgID == "" {
		return fmt.Errorf("storage: org id required")
	}
	if shardID < -1 || shardID >= s.Count {
		return fmt.Errorf("storage: shard %d out of range", shardID)
	}

	_, err := s.Shards[0].DB().ExecContext(ctx,
		`INSERT INTO org_shard_map(org_id, shard_id, reason, created_at) VALUES(?,?,?,?)
		 ON CONFLICT(org_id) DO UPDATE SET shard_id=excluded.shard_id, reason=excluded.reason`,
		orgID, shardID, reason, time.Now().UnixMilli())
	if err != nil {
		return err
	}

	s.mu.Lock()
	if shardID < 0 {
		delete(s.pinned, orgID)
		s.hot[orgID] = true
	} else {
		delete(s.hot, orgID)
		s.pinned[orgID] = shardID
	}
	s.mu.Unlock()

	return nil
}

// DBForOrg returns the *sql.DB for an organisation's shard.
func (s *ShardSet) DBForOrg(orgID string) *sql.DB {
	return s.Shards[s.ShardForOrg(orgID)].DB()
}

// Control returns the control-plane database (shard 0).
func (s *ShardSet) Control() *sql.DB {
	return s.Shards[0].DB()
}

// Close closes every shard.
func (s *ShardSet) Close() error {
	var first error

	for _, sh := range s.Shards {
		if err := sh.Close(); err != nil && first == nil {
			first = err
		}
	}

	return first
}

// OpenShards opens and migrates every shard. SQLite shards are files derived
// from the base path; Turso shards use TURSO_SHARD_<i>_URL/TOKEN.
func OpenShards(cfg *Config, count int) (*ShardSet, error) {
	if cfg == nil {
		return nil, fmt.Errorf("storage: nil shard config")
	}
	if count < 1 || count > 64 {
		return nil, fmt.Errorf("storage: shard count must be between 1 and 64, got %d", count)
	}

	set := &ShardSet{
		Count:     count,
		Shards:    make([]*SQLite, 0, count),
		pinned:    map[string]int{},
		hot:       map[string]bool{},
		healthErr: map[int]error{},
	}
	set.initBreakers(0, 0)

	for i := 0; i < count; i++ {
		shardCfg := *cfg

		switch cfg.resolvedBackend() {
		case BackendTurso:
			if i < len(cfg.ShardURLs) && cfg.ShardURLs[i] != "" {
				shardCfg.TursoURL = cfg.ShardURLs[i]
				if i < len(cfg.ShardTokens) {
					shardCfg.TursoAuthToken = cfg.ShardTokens[i]
				}
			} else if i > 0 {
				return nil, fmt.Errorf("storage: shard %d needs TURSO_SHARD_%d_URL", i, i)
			}
		default:
			if cfg.ShardDatabaseDir != "" {
				shardCfg.Path = filepath.Join(cfg.ShardDatabaseDir, fmt.Sprintf("vyzorix_shard_%d.db", i))
			} else {
				shardCfg.Path = shardPath(cfg.Path, i, count)
			}
		}

		// Telemetry shards do not hold the devices table; the telemetry table's
		// foreign key to devices cannot be satisfied there, so enforcement is off.
		// Shard 0 keeps it on because it holds the control plane.
		if i > 0 {
			shardCfg.ForeignKeys = false
		}

		db, err := Open(&shardCfg)
		if err != nil {
			return nil, fmt.Errorf("storage: open shard %d: %w", i, err)
		}

		set.Shards = append(set.Shards, db)
	}

	return set, nil
}

// shardPath derives a shard file from the base path. With one shard the base
// path is used unchanged, so a single-shard deployment keeps its old file.
func shardPath(base string, i, count int) string {
	if count <= 1 {
		return base
	}

	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)

	return fmt.Sprintf("%s_shard_%d%s", stem, i, ext)
}

// Health pings every shard and returns the failures keyed by shard index.
func (s *ShardSet) Health(ctx context.Context) map[int]error {
	out := map[int]error{}
	if s == nil {
		return out
	}
	for i, sh := range s.Shards {
		if err := sh.DB().PingContext(ctx); err != nil {
			out[i] = err
		}
	}
	return out
}
