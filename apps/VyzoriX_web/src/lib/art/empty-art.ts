import type { EmptyIllustration } from '@/lib/avatar';
import type { IllustrationName } from './catalog';

export const EMPTY_ART: Record<EmptyIllustration, IllustrationName> = {
  sources: 'folder-git-2',
  credentials: 'key-round',
  resources: 'boxes',
  activity: 'activity',
  providers: 'plug',
  overview: 'layout-dashboard',
  serviceAccounts: 'user-cog',
  scheduler: 'calendar-clock',
  browse: 'folder-search',
  access: 'door-open',
  mfa: 'fingerprint',
  members: 'users',

  notificationInbox: 'inbox',
  notificationDevices: 'smartphone',
  notificationFiltered: 'sliders-horizontal',
  notificationEmpty: 'bell-off',
};

export function emptyArtName(kind: EmptyIllustration): IllustrationName {
  return EMPTY_ART[kind];
}
