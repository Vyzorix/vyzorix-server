package audit

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// chainSeparator cannot appear in a field value, so the canonical payload is
// unambiguous.
const chainSeparator = "\x1f"

// ComputeEntryHash returns the hash that links an entry to the one before it.
//
// The payload covers the immutable facts of the event: identity, time, action,
// resource, result, message and the change values. Attribution columns
// (user_id, actor_email) are excluded because offboarding pseudonymises them,
// and the network columns (ip_address, user_agent) are excluded because the PII
// redaction sweep clears them. Both rewrites are legitimate and must not read as
// tampering.
func ComputeEntryHash(prev string, entry *Entry) string {
	metadata := ""
	if entry.Metadata != nil {
		if encoded, err := json.Marshal(entry.Metadata); err == nil {
			metadata = string(encoded)
		}
	}

	payload := strings.Join([]string{
		entry.ID,
		entry.OrgID,
		string(entry.Action),
		strconv.FormatInt(entry.CreatedAt.UnixMilli(), 10),
		entry.ResourceType,
		entry.ResourceID,
		string(entry.Result),
		entry.Message,
		metadata,
		entry.OldValue,
		entry.NewValue,
	}, chainSeparator)

	sum := sha256.Sum256([]byte(prev + chainSeparator + payload))

	return hex.EncodeToString(sum[:])
}

// ChainVerification is the outcome of one incremental verification.
type ChainVerification struct {
	// Checked is how many entries were verified in this run.
	Checked int
	// BrokenAt is the first entry that no longer matches, or empty.
	BrokenAt string
	// FromSeq is the checkpoint the run resumed from (0 for a full scan).
	FromSeq int64
	// ToSeq is the last entry verified.
	ToSeq int64
	// NewBreak is true when this run found the break, rather than rediscovering a
	// break an earlier run already recorded. It is what stops the scheduled worker
	// notifying every interval about the same unrepaired chain.
	NewBreak bool
}

// computeLegacyEntryHash is the pre-redaction-fix payload. It covered the
// network columns, so a chain written before the fix still verifies without a
// table-wide rewrite. New entries use ComputeEntryHash.
func computeLegacyEntryHash(prev string, entry *Entry) string {
	metadata := ""
	if entry.Metadata != nil {
		if encoded, err := json.Marshal(entry.Metadata); err == nil {
			metadata = string(encoded)
		}
	}

	payload := strings.Join([]string{
		entry.ID,
		entry.OrgID,
		string(entry.Action),
		strconv.FormatInt(entry.CreatedAt.UnixMilli(), 10),
		entry.ResourceType,
		entry.ResourceID,
		string(entry.Result),
		entry.Message,
		entry.IPAddress,
		entry.UserAgent,
		metadata,
		entry.OldValue,
		entry.NewValue,
	}, chainSeparator)

	sum := sha256.Sum256([]byte(prev + chainSeparator + payload))

	return hex.EncodeToString(sum[:])
}

// VerifyChain walks one organisation's audit chain in insertion order and
// reports the first entry whose stored hash no longer matches its contents or
// its predecessor. checked is how many entries were verified before the break.
// The chain is per organisation, so verifying one tenant never reads another
// tenant's entries.
//
// The oldest retained entry's predecessor may have been removed by audit
// retention, so a full scan trusts that entry's stored prev_hash as the baseline
// and verifies every link from there. Each entry's own hash is still recomputed.
func (r *Repository) VerifyChain(ctx context.Context, orgID string) (checked int, brokenAt string, err error) {
	checked, _, _, _, brokenAt, err = r.scanChain(ctx, orgID, 0, "", false)

	return checked, brokenAt, err
}

// scanChain verifies entries after fromSeq. When enforcePrev is true the first
// entry must link to expectedPrev; otherwise its stored prev_hash is the
// baseline, which is how a full scan tolerates a truncated head.
func (r *Repository) scanChain(ctx context.Context, orgID string, fromSeq int64, expectedPrev string, enforcePrev bool) (
	checked int, lastSeq int64, lastHash, baseline, brokenAt string, err error,
) {
	query := `
SELECT chain_seq, id, org_id, action, created_at, resource_type, resource_id, result, message,
       ip_address, user_agent, metadata, old_value, new_value, prev_hash, entry_hash
FROM audit_logs
WHERE COALESCE(org_id, '') = ?`
	args := []any{orgID}
	if fromSeq > 0 {
		query += ` AND chain_seq > ?`
		args = append(args, fromSeq)
	}
	query += ` ORDER BY chain_seq`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, fromSeq, expectedPrev, "", "", err
	}
	defer func() { _ = rows.Close() }()

	prev := expectedPrev
	lastSeq, lastHash = fromSeq, expectedPrev
	first := true
	for rows.Next() {
		var (
			entry                           Entry
			createdAt                       int64
			action, result                  string
			orgID, resourceType, resourceID sql.NullString
			message, ipAddress, userAgent   sql.NullString
			metadata, oldValue, newValue    sql.NullString
			prevHash, entryHash             string
		)
		if err := rows.Scan(&entry.ChainSeq, &entry.ID, &orgID, &action, &createdAt, &resourceType, &resourceID,
			&result, &message, &ipAddress, &userAgent, &metadata, &oldValue, &newValue,
			&prevHash, &entryHash); err != nil {
			return checked, lastSeq, lastHash, baseline, "", err
		}

		entry.OrgID = orgID.String
		entry.Action = Action(action)
		entry.CreatedAt = time.UnixMilli(createdAt)
		entry.ResourceType = resourceType.String
		entry.ResourceID = resourceID.String
		entry.Result = Result(result)
		entry.Message = message.String
		entry.IPAddress = ipAddress.String
		entry.UserAgent = userAgent.String
		entry.OldValue = oldValue.String
		entry.NewValue = newValue.String
		if metadata.Valid && metadata.String != "" {
			_ = json.Unmarshal([]byte(metadata.String), &entry.Metadata)
		}

		if first {
			first = false
			baseline = prevHash
			if !enforcePrev {
				prev = prevHash
			}
		}
		// Rows written before the chain existed carry no hash. They cannot be
		// verified, but they must not make every later row look tampered; the
		// unhashed prefix is skipped and the chain is verified from the first
		// hashed entry.
		if entryHash == "" {
			continue
		}
		if prevHash != prev {
			return checked, lastSeq, lastHash, baseline, entry.ID, nil
		}
		if ComputeEntryHash(prev, &entry) != entryHash && computeLegacyEntryHash(prev, &entry) != entryHash {
			return checked, lastSeq, lastHash, baseline, entry.ID, nil
		}
		prev = entryHash
		lastSeq, lastHash = entry.ChainSeq, entryHash
		checked++
	}
	if err := rows.Err(); err != nil {
		return checked, lastSeq, lastHash, baseline, "", err
	}

	return checked, lastSeq, lastHash, baseline, "", nil
}

// VerifyChainIncremental resumes from the organisation's last verified entry and
// advances the checkpoint when the run is clean. A broken chain leaves the
// checkpoint where it was, so the same break is reported until it is repaired.
func (r *Repository) VerifyChainIncremental(ctx context.Context, orgID string) (ChainVerification, error) {
	checkpoint, found, err := r.loadChainCheckpoint(ctx, orgID)
	if err != nil {
		return ChainVerification{}, err
	}

	var (
		fromSeq     int64
		expected    string
		enforcePrev bool
	)
	if found && checkpoint.VerifiedSeq > 0 {
		fromSeq, expected, enforcePrev = checkpoint.VerifiedSeq, checkpoint.VerifiedHash, true
	}

	checked, lastSeq, lastHash, _, brokenAt, err := r.scanChain(ctx, orgID, fromSeq, expected, enforcePrev)
	if err != nil {
		return ChainVerification{}, err
	}

	now := time.Now()
	if brokenAt != "" {
		if err := r.saveChainCheckpoint(ctx, orgID, checkpoint.VerifiedSeq, checkpoint.VerifiedHash, false, brokenAt, checked, now); err != nil {
			return ChainVerification{}, err
		}
	} else if err := r.saveChainCheckpoint(ctx, orgID, lastSeq, lastHash, true, "", checked, now); err != nil {
		return ChainVerification{}, err
	}

	return ChainVerification{
		Checked: checked, BrokenAt: brokenAt, FromSeq: fromSeq, ToSeq: lastSeq,
		NewBreak: brokenAt != "" && (!found || checkpoint.OK),
	}, nil
}

// OrganizationIDs lists every organisation that has an audit trail, for the
// scheduled verification.
func (r *Repository) OrganizationIDs(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT DISTINCT COALESCE(org_id, '') FROM audit_logs WHERE COALESCE(org_id, '') <> '' ORDER BY 1`)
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

// ErrChainBroken is returned by the logger wrapper when the chain no longer
// verifies.
var ErrChainBroken = fmt.Errorf("audit chain is broken")

// VerifyChain verifies one organisation's audit chain. It is nil-safe, so a
// deployment with audit disabled reports nothing rather than failing.
func (l *Logger) VerifyChain(ctx context.Context, orgID string) (int, string, error) {
	if l == nil || l.repo == nil {
		return 0, "", nil
	}

	return l.repo.VerifyChain(ctx, orgID)
}
