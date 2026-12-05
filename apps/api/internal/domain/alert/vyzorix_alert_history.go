package alert

import "context"

// Event records one state transition for audit/history queries. The
// alert_instances table holds only current state; history lives here.
type Event struct {
	Labels    map[string]string
	ID        string
	RuleID    string
	RuleName  string
	Severity  Severity
	Reason    string
	FromState State
	ToState   State
	Value     float64
	CreatedAt int64
}

// HistoryFilter narrows a transition-history query.
type HistoryFilter struct {
	RuleID    string
	FromState State
	ToState   State
	Start     int64
	End       int64
	Limit     int
	Offset    int
}

// HistoryRepository persists transition events.
type HistoryRepository interface {
	Append(ctx context.Context, evt *Event) error
	ListByOrg(ctx context.Context, orgID, ruleID string, limit int) ([]*Event, error)
	ListByOrgFiltered(ctx context.Context, orgID string, filter HistoryFilter) ([]*Event, error)
	CountByOrgFiltered(ctx context.Context, orgID string, filter HistoryFilter) (int, error)
}
