import type { GetAlertsInstancesParams } from '@vyzorix/api-client';
import {
  useGetAlertsHistory,
  useGetAlertsRules,
  useGetAlertsRulesId,
  useGetAlertsRulesIdHistory,
  usePostAlertsRules,
  usePatchAlertsRulesId,
  useDeleteAlertsRulesId,
  usePostAlertsRulesIdEvaluate,
  useGetAlertsInstances,
  useGetAlertsSummary,
  useGetAlertsSilences,
  usePostAlertsInstancesIdSilence,
  usePostAlertsRulesIdSilence,
  useDeleteAlertsSilencesId,
  usePostAlertsInstancesIdAcknowledge,
  usePostAlertsInstancesIdAssign,
  useDeleteAlertsInstancesIdAssign,
  usePostAlertsPreview,
  getAlertsHistoryExport,
} from '@/generated-rq/alerts/alert-rules';
import {
  useGetNotificationsPolicies,
  usePostNotificationsPolicies,
  usePatchNotificationsPoliciesId,
  useDeleteNotificationsPoliciesId,
} from '@/generated-rq/notification-policies/notification-policies';
import {
  useGetOncallSchedules,
  usePostOncallSchedules,
  usePatchOncallSchedulesId,
  useDeleteOncallSchedulesId,
  useGetOncallEscalationPolicies,
  usePostOncallEscalationPolicies,
  usePatchOncallEscalationPoliciesId,
  useDeleteOncallEscalationPoliciesId,
} from '@/generated-rq/on-call/on-call';

export function useAlertRules() {
  return useGetAlertsRules({ query: { refetchInterval: 30_000 } });
}

export function useAlertRule(ruleId?: string) {
  return useGetAlertsRulesId(ruleId ?? '', {
    query: { enabled: ruleId !== undefined && ruleId !== '' },
  });
}

export interface AlertHistoryFilters {
  fromState?: string;
  toState?: string;
  start?: number;
  end?: number;
}

export function useAlertHistory(
  ruleId?: string,
  limit?: number,
  offset?: number,
  filters?: AlertHistoryFilters,
) {
  return useGetAlertsRulesIdHistory(
    ruleId ?? '',
    {
      limit,
      offset,
      from_state: filters?.fromState,
      to_state: filters?.toState,
      start: filters?.start,
      end: filters?.end,
    },
    { query: { enabled: ruleId !== undefined, refetchInterval: 60_000 } },
  );
}

export interface OrgAlertHistoryParams extends AlertHistoryFilters {
  ruleId?: string;
  limit?: number;
  offset?: number;
}

export function useOrgAlertHistory(params?: OrgAlertHistoryParams) {
  return useGetAlertsHistory(
    {
      rule_id: params?.ruleId,
      limit: params?.limit,
      offset: params?.offset,
      from_state: params?.fromState,
      to_state: params?.toState,
      start: params?.start,
      end: params?.end,
    },
    { query: { refetchInterval: 60_000 } },
  );
}

export function useCreateAlertRule() {
  return usePostAlertsRules();
}

export function useUpdateAlertRule() {
  return usePatchAlertsRulesId();
}

export function useDeleteAlertRule() {
  return useDeleteAlertsRulesId();
}

export function useEvaluateAlertRule() {
  return usePostAlertsRulesIdEvaluate();
}

export function useAlertInstances(params?: GetAlertsInstancesParams) {
  return useGetAlertsInstances(params, { query: { refetchInterval: 30_000 } });
}

export function useAlertSummary() {
  return useGetAlertsSummary({ query: { refetchInterval: 30_000 } });
}

export function useSilences() {
  return useGetAlertsSilences({ query: { refetchInterval: 60_000 } });
}

export function useSilenceRule() {
  return usePostAlertsRulesIdSilence();
}

export function useSilenceInstance() {
  return usePostAlertsInstancesIdSilence();
}

export function useUnsilence() {
  return useDeleteAlertsSilencesId();
}

export function useAcknowledgeAlertInstance() {
  return usePostAlertsInstancesIdAcknowledge();
}

export function usePreviewAlertRule() {
  return usePostAlertsPreview();
}

export function useAssignAlertInstance() {
  return usePostAlertsInstancesIdAssign();
}

export function useUnassignAlertInstance() {
  return useDeleteAlertsInstancesIdAssign();
}

export function exportAlertHistory(params?: {
  ruleId?: string;
  format?: 'csv' | 'json';
  limit?: number;
}): Promise<string> {
  return getAlertsHistoryExport({
    format: params?.format ?? 'csv',
    rule_id: params?.ruleId,
    limit: params?.limit,
  });
}

export function useOnCallSchedules() {
  return useGetOncallSchedules({ query: { refetchInterval: 60_000 } });
}

export function useCreateOnCallSchedule() {
  return usePostOncallSchedules();
}

export function useUpdateOnCallSchedule() {
  return usePatchOncallSchedulesId();
}

export function useDeleteOnCallSchedule() {
  return useDeleteOncallSchedulesId();
}

export function useEscalationPolicies() {
  return useGetOncallEscalationPolicies({ query: { refetchInterval: 60_000 } });
}

export function useCreateEscalationPolicy() {
  return usePostOncallEscalationPolicies();
}

export function useUpdateEscalationPolicy() {
  return usePatchOncallEscalationPoliciesId();
}

export function useDeleteEscalationPolicy() {
  return useDeleteOncallEscalationPoliciesId();
}

export function useNotificationPolicies() {
  return useGetNotificationsPolicies({ query: { refetchInterval: 60_000 } });
}

export function useCreateNotificationPolicy() {
  return usePostNotificationsPolicies();
}

export function useUpdateNotificationPolicy() {
  return usePatchNotificationsPoliciesId();
}

export function useDeleteNotificationPolicy() {
  return useDeleteNotificationsPoliciesId();
}

export {
  ALERT_METRICS,
  ALERT_CONDITIONS,
  ALERT_STATES,
  type AlertCondition,
  type AlertInstance,
  type AlertHistoryEvent,
  type AlertMetric,
  type AlertState,
  type AlertRule,
  type AlertRuleRequest,
  type AlertInstanceEntry,
  type AlertPreviewResult,
  type AlertPreviewSeries,
  type AlertSummaryResult,
  type AlertAssignRequest,
  type AlertSilence,
  type AlertSilenceRequest,
  type GetAlertsInstancesParams,
  type NotificationPolicy,
  type NotificationPolicyRequest,
  type NotificationPolicyListResult,
  type OnCallSchedule,
  type OnCallScheduleRequest,
  type OnCallShift,
  type EscalationPolicy,
  type EscalationPolicyRequest,
  type EscalationStep,
} from '@vyzorix/api-client';
