// Command shardbackfill seeds org_shard_map with the deterministic hash
// mapping so the router can read it through its override cache. It is step 2
// of the rollout plan and is safe to rerun.
//
// go run ./cmd/shardbackfill --path ./data/vyzorix.db --shards 3
//
//	go run ./cmd/shardbackfill --url libsql://... --token "$T" --shards 3 \
//	   --hot org_hot_1 --pin org_a=2
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
)

func main() {
	var (
		url    = flag.String("url", "", "libsql:// URL (default: $TURSO_DB_URL)")
		token  = flag.String("token", "", "auth token for --url")
		path   = flag.String("path", "", "local database file (default: $DATABASE_URL)")
		shards = flag.Int("shards", envInt("SHARD_COUNT", 1), "number of shards")
		hot    = flag.String("hot", "", "comma-separated org ids to split by device hash")
		pin    = flag.String("pin", "", "comma-separated org=shard pins")
		force  = flag.Bool("force", false, "overwrite existing rows")
	)
	flag.Parse()

	cfg, target, err := buildConfig(*url, *token, *path)
	if err != nil {
		fail(err)
	}
	if *shards < 1 {
		fail(fmt.Errorf("--shards must be >= 1"))
	}

	cfg.ShardURLs, cfg.ShardTokens = shardEndpoints(*shards)
	set, err := storage.OpenShards(cfg, *shards)
	if err != nil {
		fail(err)
	}
	defer func() { _ = set.Close() }()

	ctx := context.Background()

	orgs, err := organizationIDs(ctx, set.Control())
	if err != nil {
		fail(err)
	}

	upsert := `INSERT INTO org_shard_map(org_id, shard_id, reason, created_at) VALUES(?,?,?,?)
ON CONFLICT(org_id) DO NOTHING`
	if *force {
		upsert = `INSERT INTO org_shard_map(org_id, shard_id, reason, created_at) VALUES(?,?,?,?)
ON CONFLICT(org_id) DO UPDATE SET shard_id=excluded.shard_id, reason=excluded.reason`
	}

	now := time.Now().UnixMilli()
	counts := make([]int, *shards)

	for _, org := range orgs {
		shard := set.HashShard(org)
		if _, err := set.Control().ExecContext(ctx, upsert, org, shard, "hash", now); err != nil {
			fail(fmt.Errorf("seed %s: %w", org, err))
		}
		counts[shard]++
	}

	overrides := map[string]int{}
	for _, org := range splitCSV(*hot) {
		overrides[org] = -1
	}
	for _, pair := range splitCSV(*pin) {
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) != 2 {
			fail(fmt.Errorf("--pin %q must be org=shard", pair))
		}
		n, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil || n < 0 || n >= *shards {
			fail(fmt.Errorf("--pin %q shard must be 0..%d", pair, *shards-1))
		}
		overrides[strings.TrimSpace(parts[0])] = n
	}
	for org, shard := range overrides {
		if _, err := set.Control().ExecContext(ctx, `INSERT INTO org_shard_map(org_id, shard_id, reason, created_at) VALUES(?,?,?,?) ON CONFLICT(org_id) DO UPDATE SET shard_id=excluded.shard_id, reason=excluded.reason`, org, shard, "override", now); err != nil {
			fail(fmt.Errorf("override %s: %w", org, err))
		}
	}

	fmt.Printf("target: %s\norganisations: %d\n", target, len(orgs))
	for i, n := range counts {
		fmt.Printf("shard %d: %d organisations\n", i, n)
	}
	if len(overrides) > 0 {
		fmt.Printf("overrides: %d\n", len(overrides))
	}
}

func buildConfig(url, token, path string) (*storage.Config, string, error) {
	if url != "" && path != "" {
		return nil, "", fmt.Errorf("pass --url or --path, not both")
	}
	if path == "" && url == "" {
		url = os.Getenv("TURSO_DB_URL")
	}
	if url != "" {
		if token == "" {
			token = os.Getenv("TURSO_DB_URL_TOKEN")
		}
		if token == "" {
			return nil, "", fmt.Errorf("--url needs --token or $TURSO_DB_URL_TOKEN")
		}
		return storage.DefaultTursoConfig(url, token), url, nil
	}
	if path == "" {
		path = os.Getenv("DATABASE_URL")
	}
	if path == "" {
		return nil, "", fmt.Errorf("no target: pass --path or --url, or set DATABASE_URL")
	}
	return storage.DefaultConfig(path), path, nil
}

func shardEndpoints(n int) ([]string, []string) {
	urls := make([]string, n)
	tokens := make([]string, n)
	for i := 0; i < n; i++ {
		urls[i] = os.Getenv(fmt.Sprintf("TURSO_SHARD_%d_URL", i))
		tokens[i] = os.Getenv(fmt.Sprintf("TURSO_SHARD_%d_TOKEN", i))
	}
	return urls, tokens
}

func organizationIDs(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT id FROM organizations`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func splitCSV(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func envInt(name string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
