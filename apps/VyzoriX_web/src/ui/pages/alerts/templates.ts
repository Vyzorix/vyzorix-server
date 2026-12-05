import type { AlertRuleRequest } from '@/hooks/alerts';

export interface AlertRuleTemplate {
  id: string;
  name: string;
  description: string;
  request: Partial<AlertRuleRequest>;
}

/** Built-in starting points for the rule form. They are presets, not persisted
 * server-side: selecting one fills the form and the operator can edit anything. */
export const ALERT_TEMPLATES: AlertRuleTemplate[] = [
  {
    id: 'estate-offline',
    name: 'Any device offline',
    description: 'Estate-wide offline count above zero.',
    request: {
      metric: 'device_offline_count',
      condition: 'gt',
      threshold: 0,
      for_seconds: 300,
      notify_interval_seconds: 3600,
      severity: 'warning',
      group_by: 'estate',
      on_no_data: 'no_data',
      on_error: 'error',
    },
  },
  {
    id: 'high-cpu',
    name: 'High CPU',
    description: 'Per-device CPU above 90% for 10 minutes.',
    request: {
      metric: 'device_cpu_percent',
      condition: 'gt',
      threshold: 90,
      for_seconds: 600,
      notify_interval_seconds: 3600,
      severity: 'critical',
      group_by: 'device_id',
      on_no_data: 'no_data',
      on_error: 'error',
    },
  },
  {
    id: 'low-battery',
    name: 'Low battery',
    description: 'Per-device battery below 15%.',
    request: {
      metric: 'device_battery_percent',
      condition: 'lt',
      threshold: 15,
      for_seconds: 0,
      notify_interval_seconds: 3600,
      severity: 'warning',
      group_by: 'device_id',
      on_no_data: 'no_data',
      on_error: 'error',
    },
  },
  {
    id: 'command-failures',
    name: 'Command failure rate',
    description: 'More than 10% of commands failed in the window.',
    request: {
      metric: 'command_failure_rate',
      condition: 'gt',
      threshold: 10,
      for_seconds: 300,
      notify_interval_seconds: 3600,
      severity: 'warning',
      group_by: 'estate',
      on_no_data: 'no_data',
      on_error: 'error',
    },
  },
  {
    id: 'class-offline',
    name: 'Offline by device class',
    description: 'One instance per device class.',
    request: {
      metric: 'device_offline_count',
      condition: 'gt',
      threshold: 0,
      for_seconds: 300,
      notify_interval_seconds: 3600,
      severity: 'warning',
      group_by: 'device_class',
      on_no_data: 'no_data',
      on_error: 'error',
    },
  },
];

export const SLO_TEMPLATES: AlertRuleTemplate[] = [
  {
    id: 'command-success-slo',
    name: 'Command success SLO',
    description: 'Burn rate above 2x on a 99% command-success target.',
    request: {
      kind: 'slo',
      metric: 'command_success_rate',
      condition: 'gt',
      threshold: 2,
      slo_target: 99,
      slo_window_seconds: 2592000,
      slo_short_window_seconds: 300,
      slo_long_window_seconds: 3600,
      for_seconds: 0,
      notify_interval_seconds: 3600,
      severity: 'critical',
      on_no_data: 'no_data',
      on_error: 'error',
    },
  },
  {
    id: 'device-reporting-slo',
    name: 'Device reporting SLO',
    description: 'Burn rate above 2x on a 99% device-reporting target.',
    request: {
      kind: 'slo',
      metric: 'device_reporting_rate',
      condition: 'gt',
      threshold: 2,
      slo_target: 99,
      slo_window_seconds: 2592000,
      slo_short_window_seconds: 300,
      slo_long_window_seconds: 3600,
      for_seconds: 0,
      notify_interval_seconds: 3600,
      severity: 'warning',
      on_no_data: 'no_data',
      on_error: 'error',
    },
  },
];

ALERT_TEMPLATES.push(...SLO_TEMPLATES);
