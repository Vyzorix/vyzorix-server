import { useMemo } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import {
  getGetMePrivacyQueryKey,
  useGetMePrivacy,
  useGetMePrivacyAccess,
  useGetMePrivacyDsar,
  usePatchMePrivacy,
  usePostMePrivacyAccountErasure,
  usePostMePrivacyDsar,
} from '@/generated-rq/settings/user-settings';
import type {
  PrivacyPolicy,
  PrivacySettings,
  PrivacySettingsPatch,
} from '@vyzorix/api-client/generated/schemas';

export interface PrivacyDraft {
  hideIp: boolean;
  hideLastSeen: boolean;
  hideActiveStatus: boolean;
  hideFromAudit: boolean;
  hideEmail: boolean;
  hideAvatar: boolean;
  hideRole: boolean;
  hideJoinedAt: boolean;
  hideLocation: boolean;
  hideTerminal: boolean;
  hideApps: boolean;
  contact: {
    dmPolicy: 'everyone' | 'nobody';
    mentionPolicy: 'everyone' | 'nobody';
    allowList: string[];
    muteMentionsOutsideHours: boolean;
  };
  dnd: {
    enabled: boolean;
    startMinute: number;
    endMinute: number;
    days: number[];
    timezone: string;
  };
}

export interface PrivacyPolicyState {
  memberPrivacyOverrides: boolean;
  presenceVisibility: 'everyone' | 'admins';
  redactMemberIPs: boolean;
  redactMemberEmails: boolean;
  redactMemberLocations: boolean;
  redactMemberTerminal: boolean;
  redactMemberApps: boolean;
  honourAuditHiding: boolean;
}

export const DEFAULT_PRIVACY_SETTINGS: PrivacyDraft = {
  hideIp: false,
  hideLastSeen: false,
  hideActiveStatus: false,
  hideFromAudit: false,
  hideEmail: false,
  hideAvatar: false,
  hideRole: false,
  hideJoinedAt: false,
  hideLocation: false,
  hideTerminal: false,
  hideApps: false,
  contact: {
    dmPolicy: 'everyone',
    mentionPolicy: 'everyone',
    allowList: [],
    muteMentionsOutsideHours: false,
  },
  dnd: {
    enabled: false,
    startMinute: 0,
    endMinute: 0,
    days: [],
    timezone: 'UTC',
  },
};

export const DEFAULT_PRIVACY_POLICY: PrivacyPolicyState = {
  memberPrivacyOverrides: true,
  presenceVisibility: 'everyone',
  redactMemberIPs: true,
  redactMemberEmails: true,
  redactMemberLocations: true,
  redactMemberTerminal: true,
  redactMemberApps: true,
  honourAuditHiding: true,
};

function normaliseSettings(source: PrivacySettings | undefined): PrivacyDraft {
  return {
    hideIp: source?.hide_ip ?? DEFAULT_PRIVACY_SETTINGS.hideIp,
    hideLastSeen: source?.hide_last_seen ?? DEFAULT_PRIVACY_SETTINGS.hideLastSeen,
    hideActiveStatus:
      source?.hide_active_status ?? DEFAULT_PRIVACY_SETTINGS.hideActiveStatus,
    hideFromAudit: source?.hide_from_audit ?? DEFAULT_PRIVACY_SETTINGS.hideFromAudit,
    hideEmail: source?.hide_email ?? DEFAULT_PRIVACY_SETTINGS.hideEmail,
    hideAvatar: source?.hide_avatar ?? DEFAULT_PRIVACY_SETTINGS.hideAvatar,
    hideRole: source?.hide_role ?? DEFAULT_PRIVACY_SETTINGS.hideRole,
    hideJoinedAt: source?.hide_joined_at ?? DEFAULT_PRIVACY_SETTINGS.hideJoinedAt,
    hideLocation: source?.hide_location ?? DEFAULT_PRIVACY_SETTINGS.hideLocation,
    hideTerminal: source?.hide_terminal ?? DEFAULT_PRIVACY_SETTINGS.hideTerminal,
    hideApps: source?.hide_apps ?? DEFAULT_PRIVACY_SETTINGS.hideApps,
    contact: {
      dmPolicy: source?.contact?.dm_policy === 'nobody' ? 'nobody' : 'everyone',
      mentionPolicy: source?.contact?.mention_policy === 'nobody' ? 'nobody' : 'everyone',
      allowList: source?.contact?.allow_list ?? [],
      muteMentionsOutsideHours:
        source?.contact?.mute_mentions_outside_hours ??
        DEFAULT_PRIVACY_SETTINGS.contact.muteMentionsOutsideHours,
    },
    dnd: {
      enabled: source?.dnd?.enabled ?? DEFAULT_PRIVACY_SETTINGS.dnd.enabled,
      startMinute: source?.dnd?.start_minute ?? DEFAULT_PRIVACY_SETTINGS.dnd.startMinute,
      endMinute: source?.dnd?.end_minute ?? DEFAULT_PRIVACY_SETTINGS.dnd.endMinute,
      days: source?.dnd?.days ?? DEFAULT_PRIVACY_SETTINGS.dnd.days,
      timezone: source?.dnd?.timezone ?? DEFAULT_PRIVACY_SETTINGS.dnd.timezone,
    },
  };
}

function normalisePolicy(source: PrivacyPolicy | undefined): PrivacyPolicyState {
  return {
    memberPrivacyOverrides:
      source?.member_privacy_overrides ?? DEFAULT_PRIVACY_POLICY.memberPrivacyOverrides,
    presenceVisibility: source?.presence_visibility === 'admins' ? 'admins' : 'everyone',
    redactMemberIPs: source?.redact_member_ips ?? DEFAULT_PRIVACY_POLICY.redactMemberIPs,
    redactMemberEmails:
      source?.redact_member_emails ?? DEFAULT_PRIVACY_POLICY.redactMemberEmails,
    redactMemberLocations:
      source?.redact_member_locations ?? DEFAULT_PRIVACY_POLICY.redactMemberLocations,
    redactMemberTerminal:
      source?.redact_member_terminal ?? DEFAULT_PRIVACY_POLICY.redactMemberTerminal,
    redactMemberApps: source?.redact_member_apps ?? DEFAULT_PRIVACY_POLICY.redactMemberApps,
    honourAuditHiding:
      source?.honour_audit_hiding ?? DEFAULT_PRIVACY_POLICY.honourAuditHiding,
  };
}

function sameList(left: string[], right: string[]): boolean {
  if (left.length !== right.length) return false;
  const rightSet = new Set(right);

  return left.every((value) => rightSet.has(value));
}

function sameDays(left: number[], right: number[]): boolean {
  if (left.length !== right.length) return false;
  const rightSet = new Set(right);
  return left.every((day) => rightSet.has(day));
}

export function buildPrivacyPatch(server: PrivacyDraft, draft: PrivacyDraft): PrivacySettingsPatch {
  const patch: PrivacySettingsPatch = {};

  if (draft.hideIp !== server.hideIp) patch.hide_ip = draft.hideIp;
  if (draft.hideLastSeen !== server.hideLastSeen) patch.hide_last_seen = draft.hideLastSeen;
  if (draft.hideActiveStatus !== server.hideActiveStatus) patch.hide_active_status = draft.hideActiveStatus;
  if (draft.hideFromAudit !== server.hideFromAudit) patch.hide_from_audit = draft.hideFromAudit;
  if (draft.hideEmail !== server.hideEmail) patch.hide_email = draft.hideEmail;
  if (draft.hideAvatar !== server.hideAvatar) patch.hide_avatar = draft.hideAvatar;
  if (draft.hideRole !== server.hideRole) patch.hide_role = draft.hideRole;
  if (draft.hideJoinedAt !== server.hideJoinedAt) patch.hide_joined_at = draft.hideJoinedAt;
  if (draft.hideLocation !== server.hideLocation) patch.hide_location = draft.hideLocation;
  if (draft.hideTerminal !== server.hideTerminal) patch.hide_terminal = draft.hideTerminal;
  if (draft.hideApps !== server.hideApps) patch.hide_apps = draft.hideApps;

  const contact: NonNullable<PrivacySettingsPatch['contact']> = {};
  if (draft.contact.dmPolicy !== server.contact.dmPolicy) contact.dm_policy = draft.contact.dmPolicy;
  if (draft.contact.mentionPolicy !== server.contact.mentionPolicy) {
    contact.mention_policy = draft.contact.mentionPolicy;
  }
  if (draft.contact.muteMentionsOutsideHours !== server.contact.muteMentionsOutsideHours) {
    contact.mute_mentions_outside_hours = draft.contact.muteMentionsOutsideHours;
  }
  if (!sameList(draft.contact.allowList, server.contact.allowList)) {
    contact.allow_list = draft.contact.allowList;
  }
  if (Object.keys(contact).length > 0) patch.contact = contact;

  const dnd: NonNullable<PrivacySettingsPatch['dnd']> = {};
  if (draft.dnd.enabled !== server.dnd.enabled) dnd.enabled = draft.dnd.enabled;
  if (draft.dnd.startMinute !== server.dnd.startMinute) dnd.start_minute = draft.dnd.startMinute;
  if (draft.dnd.endMinute !== server.dnd.endMinute) dnd.end_minute = draft.dnd.endMinute;
  if (draft.dnd.timezone !== server.dnd.timezone) dnd.timezone = draft.dnd.timezone;
  if (!sameDays(draft.dnd.days, server.dnd.days)) dnd.days = draft.dnd.days;
  if (Object.keys(dnd).length > 0) patch.dnd = dnd;

  return patch;
}

export function usePrivacy() {
  const query = useGetMePrivacy();
  const settings = useMemo(() => normaliseSettings(query.data?.settings), [query.data?.settings]);
  const policy = useMemo(() => normalisePolicy(query.data?.policy), [query.data?.policy]);

  return {
    settings,
    policy,
    dndActive: query.data?.dnd_active ?? false,
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    refetch: query.refetch,
  };
}

export function useUpdatePrivacy() {
  const mutation = usePatchMePrivacy();
  const queryClient = useQueryClient();

  return {
    save: async (settings: PrivacySettingsPatch) => {
      const result = await mutation.mutateAsync({ data: { settings } });
      queryClient.setQueryData(getGetMePrivacyQueryKey(), result);
      return result;
    },
    isSaving: mutation.isPending,
    isError: mutation.isError,
    error: mutation.error,
  };
}

export function usePrivacyAccess() {
  const query = useGetMePrivacyAccess();

  return {
    events: query.data?.events ?? [],
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    refetch: query.refetch,
  };
}

/** The member's own data-subject requests. */
export function useMyDsar() {
  const query = useGetMePrivacyDsar();

  return {
    requests: query.data?.requests ?? [],
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    refetch: query.refetch,
  };
}

export function useRequestMyDsar() {
  const mutation = usePostMePrivacyDsar();
  const queryClient = useQueryClient();

  return {
    request: async (reason: string) => {
      const result = await mutation.mutateAsync({ data: { reason } });
      void queryClient.invalidateQueries({ queryKey: getGetMePrivacyQueryKey() });
      void queryClient.invalidateQueries({ queryKey: ['/me/privacy/dsar'] });

      return result;
    },
    isRequesting: mutation.isPending,
    error: mutation.error,
  };
}

/**
 * Erases the account. The server demands a fresh step-up, which the API client's
 * 428 handler collects before retrying.
 */
export function useEraseAccount() {
  const mutation = usePostMePrivacyAccountErasure();

  return {
    erase: async () => {
      await mutation.mutateAsync({ data: { confirm: 'ERASE' } });
      window.location.assign('/login');
    },
    isErasing: mutation.isPending,
    error: mutation.error,
  };
}
