package organization

import (
	"context"
	"log/slog"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
)

// RetentionStore deletes aged rows for one organisation.
//
// Declared as an interface so this package does not depend on the storage layer,
// and so the service can be tested against a fake that records what it was asked
// to delete.
type RetentionStore interface {
	// OrganizationIDs returns every organisation whose retention may apply.
	OrganizationIDs(ctx context.Context) ([]string, error)
	// DeleteTelemetryBefore removes the organisation's telemetry older than cutoff.
	DeleteTelemetryBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error)
	// DeleteDeviceLogsBefore removes the organisation's device logs older than cutoff.
	DeleteDeviceLogsBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error)
	// DeleteAuditLogsBefore removes the organisation's audit entries older than cutoff.
	DeleteAuditLogsBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error)
	// RedactAuditBefore strips the PII columns from the organisation's audit
	// entries older than cutoff, keeping the event, time, action and resource.
	RedactAuditBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error)
	// DeleteExportRequestsBefore removes the organisation's export approvals
	// older than cutoff. It is the data type behind export retention.
	DeleteExportRequestsBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error)
	// DeleteApprovalsBefore removes the organisation's sensitive-action approvals
	// older than cutoff.
	DeleteApprovalsBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error)
	// ClearPresenceBefore clears last-seen history older than cutoff for the organisation's members.
	ClearPresenceBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error)
	// DeleteSessionsBefore removes the organisation's session records older than cutoff.
	DeleteSessionsBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error)
	// ClearLocationBefore clears location and network identifiers from the organisation's telemetry older than cutoff.
	ClearLocationBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error)
}

// rollupRetentionStore is implemented by stores that can also prune rollups.
type rollupRetentionStore interface {
	DeleteRollupsBefore(ctx context.Context, orgID string, cutoff time.Time) (int64, error)
}

// RetentionService applies each organisation's retention policy.
//
// Retention is a policy, not a preference: an organisation sets how long its data
// is kept, and the setting is only real if something actually deletes. Before
// this, audit cleanup existed but was never called, so the setting would have
// been a number nobody acted on.
type RetentionService struct {
	store  RetentionStore
	policy *PolicyService
	logger *slog.Logger
	now    func() time.Time
}

// NewRetentionService creates a new RetentionService.
func NewRetentionService(store RetentionStore, policySvc *PolicyService, logger *slog.Logger) *RetentionService {
	return &RetentionService{store: store, policy: policySvc, logger: logger, now: time.Now}
}

// RetentionResult is what one organisation's run removed, for the log line and
// for the tests.
type RetentionResult struct {
	Telemetry     int64
	Rollups       int64
	DeviceLogs    int64
	AuditLogs     int64
	AuditRedacted int64
	Exports       int64
	Approvals     int64
	Presence      int64
	Sessions      int64
	Locations     int64
}

// Total is the number of rows removed across all tables.
func (r RetentionResult) Total() int64 {
	return r.Telemetry + r.Rollups + r.DeviceLogs + r.AuditLogs + r.AuditRedacted + r.Exports + r.Approvals + r.Presence + r.Sessions + r.Locations
}

// RunOnce applies every organisation's retention policy exactly once.
//
// A failure for one organisation is logged and the run continues: one tenant's
// bad state must not stop every other tenant's cleanup.
func (s *RetentionService) RunOnce(ctx context.Context) (int, error) {
	orgIDs, err := s.store.OrganizationIDs(ctx)
	if err != nil {
		return 0, err
	}

	processed := 0

	for _, orgID := range orgIDs {
		if ctx.Err() != nil {
			return processed, ctx.Err()
		}

		removed, runErr := s.runForOrganization(ctx, orgID)
		if runErr != nil {
			s.logger.Error("retention run failed for organisation", "org_id", orgID, "error", runErr)

			continue
		}

		processed++

		// One line per organisation per run, not per row: a reader needs "removed
		// N rows older than D days", and per-row logging would flood the trail with
		// the cleanup's own output.
		if removed.Total() > 0 {
			s.logger.Info("retention removed rows",
				"org_id", orgID,
				"telemetry", removed.Telemetry,
				"rollups", removed.Rollups,
				"device_logs", removed.DeviceLogs,
				"audit_logs", removed.AuditLogs,
				"audit_redacted", removed.AuditRedacted,
				"exports", removed.Exports,
				"approvals", removed.Approvals,
				"presence", removed.Presence,
				"sessions", removed.Sessions,
				"locations", removed.Locations)
		}
	}

	return processed, nil
}

// runForOrganization applies one organisation's three retention settings.
//
// A zero value means "keep forever" and skips that table entirely, which is
// today's behaviour and must stay the default.
func (s *RetentionService) runForOrganization(ctx context.Context, orgID string) (RetentionResult, error) {
	resolved, err := s.policy.Effective(ctx, orgID)
	if err != nil {
		return RetentionResult{}, err
	}

	var out RetentionResult

	if days, _ := PolicyInt(resolved, policy.KeyTelemetryRetentionDays); days > 0 {
		cutoff := s.now().AddDate(0, 0, -days)

		n, delErr := s.store.DeleteTelemetryBefore(ctx, orgID, cutoff)
		if delErr != nil {
			return out, delErr
		}
		out.Telemetry = n

		if rollups, ok := s.store.(rollupRetentionStore); ok {
			rn, rollupErr := rollups.DeleteRollupsBefore(ctx, orgID, cutoff)
			if rollupErr != nil {
				return out, rollupErr
			}
			out.Rollups = rn
		}
	}

	if days, _ := PolicyInt(resolved, policy.KeyLogRetentionDays); days > 0 {
		cutoff := s.now().AddDate(0, 0, -days)

		n, delErr := s.store.DeleteDeviceLogsBefore(ctx, orgID, cutoff)
		if delErr != nil {
			return out, delErr
		}
		out.DeviceLogs = n
	}

	if days, _ := PolicyInt(resolved, policy.KeyAuditRetentionDays); days > 0 {
		// A legal hold outranks the retention window: the entries are evidence
		// until the hold is lifted, whatever the retention setting says.
		if held, _ := PolicyBool(resolved, policy.KeyAuditLegalHold); held {
			if s.logger != nil {
				s.logger.Info("audit retention skipped: legal hold", "org_id", orgID)
			}
		} else {
			cutoff := s.now().AddDate(0, 0, -days)

			n, delErr := s.store.DeleteAuditLogsBefore(ctx, orgID, cutoff)
			if delErr != nil {
				return out, delErr
			}
			out.AuditLogs = n
		}
	}

	// Redaction runs independently of deletion: an organisation may keep its
	// trail forever and still age out the personal data inside it. A legal hold
	// protects the evidence, so it stops redaction too.
	if days, _ := PolicyInt(resolved, policy.KeyAuditRedactBeforeDays); days > 0 {
		held, _ := PolicyBool(resolved, policy.KeyAuditLegalHold)
		if held {
			if s.logger != nil {
				s.logger.Info("audit redaction skipped: legal hold", "org_id", orgID)
			}
		} else {
			cutoff := s.now().AddDate(0, 0, -days)

			n, redactErr := s.store.RedactAuditBefore(ctx, orgID, cutoff)
			if redactErr != nil {
				return out, redactErr
			}
			out.AuditRedacted = n
		}
	}

	if days, _ := PolicyInt(resolved, policy.KeyExportRetentionDays); days > 0 {
		cutoff := s.now().AddDate(0, 0, -days)

		n, delErr := s.store.DeleteExportRequestsBefore(ctx, orgID, cutoff)
		if delErr != nil {
			return out, delErr
		}
		out.Exports = n
	}

	if days, _ := PolicyInt(resolved, policy.KeyApprovalRetentionDays); days > 0 {
		cutoff := s.now().AddDate(0, 0, -days)

		n, delErr := s.store.DeleteApprovalsBefore(ctx, orgID, cutoff)
		if delErr != nil {
			return out, delErr
		}
		out.Approvals = n
	}

	if days, _ := PolicyInt(resolved, policy.KeyPresenceRetentionDays); days > 0 {
		cutoff := s.now().AddDate(0, 0, -days)

		n, delErr := s.store.ClearPresenceBefore(ctx, orgID, cutoff)
		if delErr != nil {
			return out, delErr
		}
		out.Presence = n
	}

	if days, _ := PolicyInt(resolved, policy.KeySessionRetentionDays); days > 0 {
		cutoff := s.now().AddDate(0, 0, -days)

		n, delErr := s.store.DeleteSessionsBefore(ctx, orgID, cutoff)
		if delErr != nil {
			return out, delErr
		}
		out.Sessions = n
	}

	if days, _ := PolicyInt(resolved, policy.KeyLocationRetentionDays); days > 0 {
		cutoff := s.now().AddDate(0, 0, -days)

		n, delErr := s.store.ClearLocationBefore(ctx, orgID, cutoff)
		if delErr != nil {
			return out, delErr
		}
		out.Locations = n
	}

	return out, nil
}
