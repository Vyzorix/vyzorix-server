import { describe, expect, it } from 'vitest';
import { buildPrivacyPatch, DEFAULT_PRIVACY_SETTINGS } from '@/hooks/privacy';

describe('buildPrivacyPatch', () => {
  it('returns an empty patch when nothing changed', () => {
    expect(buildPrivacyPatch(DEFAULT_PRIVACY_SETTINGS, DEFAULT_PRIVACY_SETTINGS)).toEqual({});
  });

  it('sends only the visibility fields that changed', () => {
    const draft = { ...DEFAULT_PRIVACY_SETTINGS, hideIp: true, hideFromAudit: true };
    expect(buildPrivacyPatch(DEFAULT_PRIVACY_SETTINGS, draft)).toEqual({
      hide_ip: true,
      hide_from_audit: true,
    });
  });

  it('sends only the do-not-disturb fields that changed', () => {
    const draft = {
      ...DEFAULT_PRIVACY_SETTINGS,
      dnd: { ...DEFAULT_PRIVACY_SETTINGS.dnd, enabled: true, startMinute: 60 },
    };
    expect(buildPrivacyPatch(DEFAULT_PRIVACY_SETTINGS, draft)).toEqual({
      dnd: { enabled: true, start_minute: 60 },
    });
  });

  it('sends an empty day list when every day is cleared', () => {
    const server = {
      ...DEFAULT_PRIVACY_SETTINGS,
      dnd: { ...DEFAULT_PRIVACY_SETTINGS.dnd, enabled: true, days: [1, 2] },
    };
    const draft = {
      ...DEFAULT_PRIVACY_SETTINGS,
      dnd: { ...DEFAULT_PRIVACY_SETTINGS.dnd, enabled: true, days: [] },
    };
    expect(buildPrivacyPatch(server, draft)).toEqual({ dnd: { days: [] } });
  });

  it('ignores day order when comparing', () => {
    const server = {
      ...DEFAULT_PRIVACY_SETTINGS,
      dnd: { ...DEFAULT_PRIVACY_SETTINGS.dnd, days: [1, 2] },
    };
    const draft = {
      ...DEFAULT_PRIVACY_SETTINGS,
      dnd: { ...DEFAULT_PRIVACY_SETTINGS.dnd, days: [2, 1] },
    };
    expect(buildPrivacyPatch(server, draft)).toEqual({});
  });
});

describe('buildPrivacyPatch profile fields', () => {
  it('sends every profile field that changed', () => {
    const draft = {
      ...DEFAULT_PRIVACY_SETTINGS,
      hideActiveStatus: true,
      hideEmail: true,
      hideAvatar: true,
      hideRole: true,
      hideJoinedAt: true,
      hideLocation: true,
    };
    expect(buildPrivacyPatch(DEFAULT_PRIVACY_SETTINGS, draft)).toEqual({
      hide_active_status: true,
      hide_email: true,
      hide_avatar: true,
      hide_role: true,
      hide_joined_at: true,
      hide_location: true,
    });
  });
});

describe('buildPrivacyPatch terminal and app surfaces', () => {
  it('sends terminal and app visibility when they changed', () => {
    const draft = { ...DEFAULT_PRIVACY_SETTINGS, hideTerminal: true, hideApps: true };
    expect(buildPrivacyPatch(DEFAULT_PRIVACY_SETTINGS, draft)).toEqual({
      hide_terminal: true,
      hide_apps: true,
    });
  });
});

describe('buildPrivacyPatch contact controls', () => {
  it('sends only the contact fields that changed', () => {
    const draft = {
      ...DEFAULT_PRIVACY_SETTINGS,
      contact: {
        ...DEFAULT_PRIVACY_SETTINGS.contact,
        dmPolicy: 'nobody' as const,
        allowList: ['user-9'],
      },
    };
    expect(buildPrivacyPatch(DEFAULT_PRIVACY_SETTINGS, draft)).toEqual({
      contact: { dm_policy: 'nobody', allow_list: ['user-9'] },
    });
  });

  it('ignores allow-list order', () => {
    const server = {
      ...DEFAULT_PRIVACY_SETTINGS,
      contact: { ...DEFAULT_PRIVACY_SETTINGS.contact, allowList: ['a', 'b'] },
    };
    const draft = {
      ...DEFAULT_PRIVACY_SETTINGS,
      contact: { ...DEFAULT_PRIVACY_SETTINGS.contact, allowList: ['b', 'a'] },
    };
    expect(buildPrivacyPatch(server, draft)).toEqual({});
  });
});
