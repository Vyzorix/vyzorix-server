import type { AlertRule, AlertRuleRequest } from '@/hooks/alerts';

export function requestFromRule(
  rule: AlertRule,
  overrides: Partial<AlertRuleRequest> = {},
): AlertRuleRequest {
  return {
    name: rule.name ?? '',
    metric: rule.metric ?? 'device_offline_count',
    condition: rule.condition ?? 'gt',
    severity: rule.severity ?? 'warning',
    group_by: rule.group_by ?? '',
    kind: rule.kind ?? 'threshold',
    slo_target: rule.slo_target ?? 99,
    slo_window_seconds: rule.slo_window_seconds ?? 2592000,
    slo_short_window_seconds: rule.slo_short_window_seconds ?? 300,
    slo_long_window_seconds: rule.slo_long_window_seconds ?? 3600,
    labels: rule.labels ?? {},
    annotations: rule.annotations ?? {},
    threshold: rule.threshold ?? 0,
    for_seconds: rule.for_seconds ?? 0,
    notify_interval_seconds: rule.notify_interval_seconds ?? 0,
    on_no_data: rule.on_no_data ?? 'ignore',
    on_error: rule.on_error ?? 'error',
    webhook_url: rule.webhook_url ?? '',
    enabled: rule.enabled ?? true,
    ...overrides,
  };
}

export type AlertSeverity = 'info' | 'warning' | 'critical';

export const SEVERITY_OPTIONS: { value: AlertSeverity; label: string }[] = [
  { value: 'info', label: 'Info' },
  { value: 'warning', label: 'Warning' },
  { value: 'critical', label: 'Critical' },
];

export const RULE_KIND_OPTIONS = [
  { value: 'threshold', label: 'Threshold' },
  { value: 'slo', label: 'SLO burn rate' },
];

export const SLO_METRIC_OPTIONS = [
  { value: 'command_success_rate', label: 'Command success rate (%)' },
  { value: 'device_reporting_rate', label: 'Device reporting rate (%)' },
];

export const GROUP_BY_OPTIONS = [
  { value: '', label: 'Metric default' },
  { value: 'estate', label: 'Estate (one instance)' },
  { value: 'device_class', label: 'Per device class' },
  { value: 'device_id', label: 'Per device' },
];

export function groupByLabel(groupBy?: string): string {
  switch (groupBy) {
    case 'estate':
      return 'Estate';
    case 'device_class':
      return 'Device class';
    case 'device_id':
      return 'Device';
    default:
      return 'Metric default';
  }
}

export function severityLabel(severity?: string): string {
  switch (severity) {
    case 'info':
      return 'info';
    case 'critical':
      return 'critical';
    default:
      return 'warning';
  }
}

// Tag colorIndex: 1 success, 2 warning, 3 error, 4 info (TAG_COLORS order).
export function severityColor(severity?: string): number {
  switch (severity) {
    case 'info':
      return 4;
    case 'critical':
      return 3;
    default:
      return 2;
  }
}

export function worstState(rule: AlertRule): string {
  const states = (rule.instances ?? []).map((instance) => instance.state ?? 'inactive');
  for (const candidate of ['firing', 'pending', 'error', 'no_data']) {
    if (states.includes(candidate)) return candidate;
  }
  return 'inactive';
}

export function alertStateColor(state?: string): number {
  switch (state) {
    case 'inactive':
      return 1;
    case 'pending':
      return 2;
    case 'firing':
      return 3;
    case 'error':
      return 3;
    case 'no_data':
      return 4;
    default:
      return 0;
  }
}

export function alertStateLabel(state?: string): string {
  return (state ?? 'unknown').replaceAll('_', ' ');
}

export function metricLabel(metric?: string): string {
  switch (metric) {
    case 'device_offline_count':
      return 'Offline devices (count)';
    case 'device_offline_percent':
      return 'Offline devices (%)';
    case 'command_failure_rate':
      return 'Command failure rate (%)';
    default:
      return metric ?? '—';
  }
}

export function conditionLabel(condition?: string): string {
  switch (condition) {
    case 'gt':
      return '>';
    case 'gte':
      return '≥';
    case 'lt':
      return '<';
    case 'lte':
      return '≤';
    default:
      return condition ?? '—';
  }
}

export function policyLabel(policy?: string): string {
  return (policy ?? '—').replaceAll('_', ' ');
}

export function formatAlertValue(value?: number): string {
  return value === undefined ? '—' : Number.isInteger(value) ? String(value) : value.toFixed(2);
}

export const ALERT_STATE_OPTIONS = [
  { value: 'all', label: 'All states' },
  { value: 'firing', label: 'Firing' },
  { value: 'pending', label: 'Pending' },
  { value: 'no_data', label: 'No data' },
  { value: 'error', label: 'Error' },
  { value: 'inactive', label: 'Inactive' },
];

export const ALERT_METRIC_OPTIONS = [
  { value: 'device_offline_count', label: 'Offline devices (count)' },
  { value: 'device_offline_percent', label: 'Offline devices (%)' },
  { value: 'command_failure_rate', label: 'Command failure rate (%)' },
];

export const ALERT_CONDITION_OPTIONS = [
  { value: 'gt', label: 'Greater than' },
  { value: 'gte', label: 'Greater than or equal' },
  { value: 'lt', label: 'Less than' },
  { value: 'lte', label: 'Less than or equal' },
];

export const NO_DATA_OPTIONS = [
  { value: 'ignore', label: 'Ignore' },
  { value: 'no_data', label: 'Report no data' },
  { value: 'resolve', label: 'Resolve' },
];

export const ON_ERROR_OPTIONS = [
  { value: 'ignore', label: 'Ignore' },
  { value: 'error', label: 'Report error' },
  { value: 'resolve', label: 'Resolve' },
];
