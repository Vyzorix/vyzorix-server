import { type NavSection, type PageTabDef } from './nav-model';
import { PROVISIONING_PAGE_TABS } from '@/lib/provisioning/provisioning-tabs';

export type { PageTabDef };

export const pageTabs: Record<string, PageTabDef[]> = {
  '/app': [{ id: 'overview', text: 'Overview' }],
  '/app/devices': [{ id: 'overview', text: 'Overview' }],
  '/app/apps': [
    { id: 'deployed', text: 'Deployed' },
    { id: 'catalog', text: 'Catalog' },
    { id: 'exposure', text: 'Exposure' },
  ],
  '/app/permissions': [{ id: 'members', text: 'Members' }],
  '/app/telemetry': [{ id: 'overview', text: 'Overview' }],
  '/app/updates': [
    { id: 'overview', text: 'Overview' },
    { id: 'versions', text: 'Versions' },
    { id: 'pushes', text: 'Pushes' },
    { id: 'changelog', text: 'Changelog' },
  ],
  '/app/alerts': [
    { id: 'overview', text: 'Overview' },
    { id: 'rules', text: 'Rules' },
    { id: 'active', text: 'Active' },
    { id: 'history', text: 'History' },
    { id: 'contact-points', text: 'Contact points', requires: ['settings.read'] },
    { id: 'routing', text: 'Routing', requires: ['settings.read'] },
    { id: 'on-call', text: 'On-call', requires: ['alerts.read'] },
  ],
  '/app/logs': [
    { id: 'entries', text: 'Entries' },
    { id: 'volume', text: 'Volume' },
  ],
  '/app/terminal': [
    { id: 'session', text: 'Session' },
    { id: 'files', text: 'Files' },
    { id: 'recordings', text: 'Recordings' },
    { id: 'limits', text: 'Access & limits' },
  ],
  '/app/profile': [
    { id: 'profile', text: 'Profile' },
    { id: 'preferences', text: 'Preferences' },
    { id: 'notifications', text: 'Notifications' },
    { id: 'security', text: 'Security' },
  ],
  '/app/admin/default-preferences': [{ id: 'overview', text: 'Overview' }],
  '/app/admin/provisioning': PROVISIONING_PAGE_TABS,
  '/app/admin/users': [{ id: 'overview', text: 'Overview' }],
  '/app/admin/service-accounts': [{ id: 'overview', text: 'Overview' }],
  '/app/admin/authentication': [{ id: 'overview', text: 'Overview' }],
  '/app/api-keys': [
    { id: 'keys', text: 'Keys' },
    { id: 'usage', text: 'Usage' },
  ],
};

export const appNav: NavSection[] = [
  {
    id: 'devices',
    label: 'Devices',
    items: [
      { id: 'home', text: 'Home', url: '/app', icon: 'home' },
      { id: 'devices', text: 'Devices', url: '/app/devices', icon: 'smartphone' },
      {
        id: 'apps',
        text: 'Apps',
        url: '/app/apps',
        icon: 'box',
        children: [
          { id: 'deployed', text: 'Deployed', url: '/app/apps?tab=deployed' },
          { id: 'catalog', text: 'Catalog', url: '/app/apps?tab=catalog' },
          { id: 'exposure', text: 'Exposure', url: '/app/apps?tab=exposure' },
        ],
      },
      { id: 'telemetry', text: 'Telemetry', url: '/app/telemetry', icon: 'activity' },
    ],
  },
  {
    id: 'operations',
    label: 'Operations',
    items: [
      {
        id: 'updates',
        text: 'Updates',
        url: '/app/updates',
        icon: 'download',
        children: [
          { id: 'overview', text: 'Overview', url: '/app/updates?tab=overview' },
          { id: 'versions', text: 'Versions', url: '/app/updates?tab=versions' },
          { id: 'pushes', text: 'Pushes', url: '/app/updates?tab=pushes' },
          { id: 'changelog', text: 'Changelog', url: '/app/updates?tab=changelog' },
        ],
      },
      {
        id: 'alerts',
        text: 'Alerts',
        url: '/app/alerts',
        icon: 'bell',
        children: [
          { id: 'overview', text: 'Overview', url: '/app/alerts?tab=overview' },
          { id: 'rules', text: 'Rules', url: '/app/alerts?tab=rules' },
          { id: 'active', text: 'Active', url: '/app/alerts?tab=active' },
          { id: 'history', text: 'History', url: '/app/alerts?tab=history' },
          {
            id: 'contact-points',
            text: 'Contact points',
            url: '/app/alerts?tab=contact-points',
            requires: ['settings.read'],
          },
          {
            id: 'routing',
            text: 'Routing',
            url: '/app/alerts?tab=routing',
            requires: ['settings.read'],
          },
          {
            id: 'on-call',
            text: 'On-call',
            url: '/app/alerts?tab=on-call',
            requires: ['alerts.read'],
          },
        ],
      },
      {
        id: 'logs',
        text: 'Logs',
        url: '/app/logs',
        icon: 'file-text',
        children: [
          { id: 'entries', text: 'Entries', url: '/app/logs?tab=entries' },
          { id: 'volume', text: 'Volume', url: '/app/logs?tab=volume' },
        ],
      },
      {
        id: 'terminal',
        text: 'Terminal',
        url: '/app/terminal',
        icon: 'terminal',
        children: [
          { id: 'session', text: 'Session', url: '/app/terminal?tab=session' },
          { id: 'files', text: 'Files', url: '/app/terminal?tab=files' },
          { id: 'recordings', text: 'Recordings', url: '/app/terminal?tab=recordings' },
          { id: 'limits', text: 'Access & limits', url: '/app/terminal?tab=limits' },
        ],
      },
    ],
  },
  {
    id: 'administration',
    label: 'Administration',
    items: [
      {
        id: 'general',
        text: 'General',
        url: '/app/admin/provisioning',
        icon: 'settings',

        children: [{ id: 'provisioning', text: 'Provisioning', url: '/app/admin/provisioning' }],
      },
      {
        id: 'permissions',
        text: 'Permissions',
        url: '/app/permissions',
        icon: 'permissions',
        requires: ['members.read'],
      },
      {
        id: 'users-and-access',
        text: 'Users and access',
        url: '/app/admin/users',
        icon: 'users',
        children: [
          { id: 'users', text: 'Users', url: '/app/admin/users' },
          { id: 'service-accounts', text: 'Service accounts', url: '/app/admin/service-accounts' },

          { id: 'instance-admins', text: 'Instance admins', url: '/app/admin/instance-admins', requiresInstanceAdmin: true },
        ],
      },
      { id: 'authentication', text: 'Authentication', url: '/app/admin/authentication', icon: 'log-in' },
    ],
  },
  {
    id: 'developer',
    label: 'Developer',
    items: [
      {
        id: 'api-keys',
        text: 'API keys',
        url: '/app/api-keys',
        icon: 'key',
        children: [
          { id: 'keys', text: 'Keys', url: '/app/api-keys?tab=keys' },
          { id: 'usage', text: 'Usage', url: '/app/api-keys?tab=usage' },
        ],
      },
    ],
  },
];
