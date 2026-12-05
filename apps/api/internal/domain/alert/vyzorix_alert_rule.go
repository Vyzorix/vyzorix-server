// Package alert provides the alerting domain: org-scoped rules that evaluate
// estate metrics against thresholds and a state machine that tracks each rule's
// instance through inactive → pending → firing → resolved transitions.
package alert

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// ErrNotFound is returned when an alert rule is not found.
var ErrNotFound = errors.New("alert rule not found")

// Metric is an estate-level measurement a rule can evaluate.
type Metric string

const (
	// MetricDeviceOfflineCount counts devices in the org currently offline.
	MetricDeviceOfflineCount Metric = "device_offline_count"
	// MetricDeviceOfflinePercent is the share of the org's estate that is offline (0-100).
	MetricDeviceOfflinePercent Metric = "device_offline_percent"
	// MetricCommandFailureRate is the percent of commands failed within the
	// evaluation window (0-100).
	MetricCommandFailureRate Metric = "command_failure_rate"
	// Device telemetry metrics. Each is evaluated from the latest sample per
	// device; the unlabeled series is the estate aggregate.
	MetricDeviceCPUPercent                 Metric = "device_cpu_percent"
	MetricDeviceMemoryPercent              Metric = "device_memory_percent"
	MetricDeviceAppHeapPercent             Metric = "device_app_heap_percent"
	MetricDeviceBatteryPercent             Metric = "device_battery_percent"
	MetricDeviceBatteryTemp                Metric = "device_battery_temp"
	MetricDeviceNetworkUtilPercent         Metric = "device_network_utilization_percent"
	MetricDeviceNetworkRxKbps              Metric = "device_network_rx_kbps"
	MetricDeviceNetworkTxKbps              Metric = "device_network_tx_kbps"
	MetricDeviceContainerRxKbps            Metric = "device_container_rx_kbps"
	MetricDeviceContainerTxKbps            Metric = "device_container_tx_kbps"
	MetricDeviceRiskScore                  Metric = "device_risk_score"
	MetricDeviceThermalStatus              Metric = "device_thermal_status"
	MetricDeviceThermalHeadroom            Metric = "device_thermal_headroom"
	MetricDeviceStorageFreePercent         Metric = "device_storage_free_percent"
	MetricDeviceStorageEmulatedFreePercent Metric = "device_storage_emulated_free_percent"
	MetricDeviceGCTimeMs                   Metric = "device_gc_time_ms"
	MetricDevicePSSBytes                   Metric = "device_pss_bytes"
	MetricDeviceThreadCount                Metric = "device_thread_count"
	MetricDeviceWifiRssiDbm                Metric = "device_wifi_rssi_dbm"
	// SLO metrics are percentages (0-100) over a window. An SLO rule turns
	// them into a burn rate against its target.
	MetricCommandSuccessRate  Metric = "command_success_rate"
	MetricDeviceReportingRate Metric = "device_reporting_rate"
)

// Valid reports whether the metric is a known measurement.
func (m Metric) Valid() bool {
	switch m {
	case MetricDeviceOfflineCount, MetricDeviceOfflinePercent, MetricCommandFailureRate,
		MetricDeviceCPUPercent, MetricDeviceMemoryPercent, MetricDeviceAppHeapPercent,
		MetricDeviceBatteryPercent, MetricDeviceBatteryTemp, MetricDeviceNetworkUtilPercent,
		MetricDeviceNetworkRxKbps, MetricDeviceNetworkTxKbps, MetricDeviceContainerRxKbps,
		MetricDeviceContainerTxKbps, MetricDeviceRiskScore,
		MetricDeviceThermalStatus, MetricDeviceThermalHeadroom,
		MetricDeviceStorageFreePercent, MetricDeviceStorageEmulatedFreePercent,
		MetricDeviceGCTimeMs, MetricDevicePSSBytes, MetricDeviceThreadCount,
		MetricDeviceWifiRssiDbm, MetricCommandSuccessRate, MetricDeviceReportingRate:
		return true
	}
	return false
}

// Condition compares an observed value against the rule threshold.
type Condition string

const (
	ConditionGt  Condition = "gt"
	ConditionGte Condition = "gte"
	ConditionLt  Condition = "lt"
	ConditionLte Condition = "lte"
)

// Valid reports whether the condition is a known comparator.
func (c Condition) Valid() bool {
	switch c {
	case ConditionGt, ConditionGte, ConditionLt, ConditionLte:
		return true
	}
	return false
}

// Breached reports whether the observed value satisfies the condition against
// the threshold.
func (c Condition) Breached(value, threshold float64) bool {
	switch c {
	case ConditionGt:
		return value > threshold
	case ConditionGte:
		return value >= threshold
	case ConditionLt:
		return value < threshold
	case ConditionLte:
		return value <= threshold
	}
	return false
}

// RuleKind selects the evaluation model.
type RuleKind string

const (
	// KindThreshold compares a metric against a threshold (the default).
	KindThreshold RuleKind = "threshold"
	// KindSLO evaluates an SLI against a target and alerts on burn rate.
	KindSLO RuleKind = "slo"
)

// Valid reports whether the kind is known. The empty string means threshold.
func (k RuleKind) Valid() bool {
	switch k {
	case "", KindThreshold, KindSLO:
		return true
	}
	return false
}

// Effective returns the kind to evaluate.
func (k RuleKind) Effective() RuleKind {
	if k == "" {
		return KindThreshold
	}
	return k
}

// Rule is an org-scoped alert definition evaluated on a fixed cadence.
type Rule struct {
	CreatedAt             time.Time
	UpdatedAt             time.Time
	Labels                map[string]string
	Annotations           map[string]string
	WebhookURL            string
	OnNoData              NoDataPolicy
	GroupBy               GroupBy
	Kind                  RuleKind
	OnError               ErrorPolicy
	Severity              Severity
	Condition             Condition
	Metric                Metric
	ID                    string
	OrgID                 string
	Name                  string
	SLOLongWindowSeconds  int
	SLOShortWindowSeconds int
	SLOWindowSeconds      int
	SLOTarget             float64
	ForSeconds            int
	NotifyIntervalSeconds int
	Threshold             float64
	Enabled               bool
}

// Severity ranks how urgent a rule is. It is first-class metadata (never
// derived from the metric or threshold) and is the primary routing matcher for
// notification policies.
type Severity string

const (
	// SeverityInfo is informational: worth recording, not worth waking anyone.
	SeverityInfo Severity = "info"
	// SeverityWarning is the default for rules that omit a severity.
	SeverityWarning Severity = "warning"
	// SeverityCritical is an urgent condition that should page a human.
	SeverityCritical Severity = "critical"
)

// DefaultSeverity is applied when a rule has no severity. Keeping the default
// in the domain means storage, routing and the API agree on it.
const DefaultSeverity = SeverityWarning

// Valid reports whether the severity is known. The empty string is accepted and
// means "use the default".
func (s Severity) Valid() bool {
	switch s {
	case "", SeverityInfo, SeverityWarning, SeverityCritical:
		return true
	}
	return false
}

// Effective returns the severity that should be used for routing and display.
func (s Severity) Effective() Severity {
	if s == "" {
		return DefaultSeverity
	}
	return s
}

// GroupBy selects how a rule's metric series fan out into instances.
type GroupBy string

const (
	// GroupByAuto keeps the metric's default fan-out (device_class for offline
	// metrics, device_id for telemetry, estate for command failure).
	GroupByAuto GroupBy = ""
	// GroupByEstate collapses to the single unlabeled estate aggregate.
	GroupByEstate GroupBy = "estate"
	// GroupByDeviceClass emits one instance per device class.
	GroupByDeviceClass GroupBy = "device_class"
	// GroupByDeviceID emits one instance per device.
	GroupByDeviceID GroupBy = "device_id"
)

// Valid reports whether the grouping is known. The empty string is auto.
func (g GroupBy) Valid() bool {
	switch g {
	case GroupByAuto, GroupByEstate, GroupByDeviceClass, GroupByDeviceID:
		return true
	}
	return false
}

// MergedLabels overlays an instance's fan-out labels on the rule's static
// labels. Instance labels win so a metric's device_class/device_id cannot be
// shadowed by a rule author.
func (r *Rule) MergedLabels(instance map[string]string) map[string]string {
	merged := make(map[string]string, len(r.Labels)+len(instance))
	for key, value := range r.Labels {
		merged[key] = value
	}
	for key, value := range instance {
		merged[key] = value
	}
	return merged
}

// maxRuleMetadataEntries bounds labels/annotations so a rule payload cannot
// become an unbounded blob in the database or a notification.
const maxRuleMetadataEntries = 32

func validateRuleMetadata(kind string, values map[string]string) error {
	if len(values) > maxRuleMetadataEntries {
		return fmt.Errorf("%s cannot have more than %d entries", kind, maxRuleMetadataEntries)
	}
	for key, value := range values {
		if strings.TrimSpace(key) == "" {
			return fmt.Errorf("%s keys cannot be empty", kind)
		}
		if len(key) > 128 {
			return fmt.Errorf("%s key %q is too long", kind, key)
		}
		if len(value) > 1024 {
			return fmt.Errorf("%s value for %q is too long", kind, key)
		}
	}
	return nil
}

// NoDataPolicy routes the instance when the metric source has no signal.
type NoDataPolicy string

const (
	// NoDataIgnore leaves the instance untouched (legacy default).
	NoDataIgnore NoDataPolicy = "ignore"
	// NoDataNoData transitions the instance to no_data.
	NoDataNoData NoDataPolicy = "no_data"
	// NoDataResolve resolves the instance exactly like a recovered value.
	NoDataResolve NoDataPolicy = "resolve"
)

// Valid reports whether the policy is known. The empty string means the
// legacy default (ignore).
func (p NoDataPolicy) Valid() bool {
	switch p {
	case "", NoDataIgnore, NoDataNoData, NoDataResolve:
		return true
	}
	return false
}

// ErrorPolicy routes the instance when the metric source fails.
type ErrorPolicy string

const (
	// ErrorIgnore leaves the instance untouched (legacy default).
	ErrorIgnore ErrorPolicy = "ignore"
	// ErrorError transitions the instance to error.
	ErrorError ErrorPolicy = "error"
	// ErrorResolve resolves the instance exactly like a recovered value.
	ErrorResolve ErrorPolicy = "resolve"
)

// Valid reports whether the policy is known. The empty string means the
// legacy default (ignore).
func (p ErrorPolicy) Valid() bool {
	switch p {
	case "", ErrorIgnore, ErrorError, ErrorResolve:
		return true
	}
	return false
}

// Validate checks the rule is well-formed and internally consistent.
func (r *Rule) Validate() error {
	if strings.TrimSpace(r.OrgID) == "" {
		return errors.New("org_id is required")
	}
	if strings.TrimSpace(r.Name) == "" {
		return errors.New("name is required")
	}
	if err := r.validateEnums(); err != nil {
		return err
	}
	if r.ForSeconds < 0 {
		return errors.New("for_seconds cannot be negative")
	}
	if r.NotifyIntervalSeconds < 0 {
		return errors.New("notify_interval_seconds cannot be negative")
	}
	if err := r.validateSLOSettings(); err != nil {
		return err
	}
	if err := validateRuleMetadata("labels", r.Labels); err != nil {
		return err
	}
	if err := validateRuleMetadata("annotations", r.Annotations); err != nil {
		return err
	}
	return validateWebhookURL(r.WebhookURL)
}

// validateEnums checks that every enumerated field carries a known value.
func (r *Rule) validateEnums() error {
	if !r.Metric.Valid() {
		return fmt.Errorf("invalid metric %q", r.Metric)
	}
	if !r.Condition.Valid() {
		return fmt.Errorf("invalid condition %q", r.Condition)
	}
	if !r.OnNoData.Valid() {
		return fmt.Errorf("invalid on_no_data %q", r.OnNoData)
	}
	if !r.OnError.Valid() {
		return fmt.Errorf("invalid on_error %q", r.OnError)
	}
	if !r.Severity.Valid() {
		return fmt.Errorf("invalid severity %q", r.Severity)
	}
	if !r.GroupBy.Valid() {
		return fmt.Errorf("invalid group_by %q", r.GroupBy)
	}
	if !r.Kind.Valid() {
		return fmt.Errorf("invalid kind %q", r.Kind)
	}
	return nil
}

// validateSLOSettings checks the SLO-only fields when the rule is an SLO rule.
func (r *Rule) validateSLOSettings() error {
	if r.Kind.Effective() != KindSLO {
		return nil
	}
	if r.Metric != MetricCommandSuccessRate && r.Metric != MetricDeviceReportingRate {
		return fmt.Errorf("SLO rules require an SLO metric, got %q", r.Metric)
	}
	if r.SLOTarget <= 0 || r.SLOTarget >= 100 {
		return errors.New("slo_target must be between 0 and 100 (exclusive)")
	}
	if r.SLOWindowSeconds <= 0 || r.SLOShortWindowSeconds <= 0 || r.SLOLongWindowSeconds <= 0 {
		return errors.New("SLO windows must be positive")
	}
	if r.SLOShortWindowSeconds > r.SLOLongWindowSeconds {
		return errors.New("slo_short_window_seconds cannot exceed slo_long_window_seconds")
	}
	if r.SLOLongWindowSeconds > r.SLOWindowSeconds {
		return errors.New("slo_long_window_seconds cannot exceed slo_window_seconds")
	}
	return nil
}

// validateWebhookURL accepts an empty URL or an absolute http(s) URL.
func validateWebhookURL(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("invalid webhook_url %q", raw)
	}
	return nil
}

// ForDuration returns the pending duration before a breached rule fires.
func (r *Rule) ForDuration() time.Duration {
	return time.Duration(r.ForSeconds) * time.Second
}

// Repository persists alert rules.
type Repository interface {
	// Save upserts a rule.
	Save(ctx context.Context, rule *Rule) error
	// GetByID returns a rule or ErrNotFound.
	GetByID(ctx context.Context, id string) (*Rule, error)
	// ListByOrg returns all rules of an org ordered by name.
	ListByOrg(ctx context.Context, orgID string) ([]*Rule, error)
	// ListEnabled returns all enabled rules across orgs (used by the evaluator).
	ListEnabled(ctx context.Context) ([]*Rule, error)
	// Delete removes a rule, returning whether it existed.
	Delete(ctx context.Context, id string) (bool, error)
}
