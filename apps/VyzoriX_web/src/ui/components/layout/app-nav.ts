import { type NavSection, type PageTabDef } from './nav-model';
import { PROVISIONING_PAGE_TABS } from '@/lib/provisioning/provisioning-tabs';

export type { PageTabDef };

export const pageTabs: Record<string, PageTabDef[]> = {
  '/app': [{ id: 'overview', text: 'Overview' }],
  '/app/overview': [{ id: 'overview', text: 'Overview' }],
  '/app/devices': [{ id: 'overview', text: 'Overview' }],
  '/app/apps': [
    { id: 'deployed', text: 'Deployed' },
    { id: 'catalog', text: 'Catalog' },
    { id: 'exposure', text: 'Exposure' },
  ],
  '/app/permissions': [{ id: 'members', text: 'Members' }],
  '/app/telemetry': [
    { id: 'overview', text: 'Overview' },
    { id: 'charts', text: 'Charts' },
  ],
  '/app/updates': [{ id: 'assets', text: 'Assets', requires: ['assets.read'] }],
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
  '/app/admin/sign-in-policy': [{ id: 'overview', text: 'Overview' }],
  '/app/authentication': [{ id: 'overview', text: 'Overview' }],
  '/app/api-keys': [
    { id: 'keys', text: 'Keys' },
    { id: 'usage', text: 'Usage' },
  ],
};

export const appNav: NavSection[] = [
  {
    id: 'organisation',
    label: 'Organisation',
    items: [
      {
        id: 'overview',
        text: 'Organisation overview',
        url: '/app/overview',
        icon: 'home',
        requiresOrganization: true,
      },
    ],
  },
  {
    id: 'devices',
    label: 'Devices',
    items: [
      { id: 'devices', text: 'Devices', url: '/app/devices',
        requiresOrganization: true,
        requiresDevices: true, icon: 'smartphone' },
      {
        id: 'apps',
        text: 'Apps',
        url: '/app/apps',
        requiresOrganization: true,
        requiresDevices: true,
        icon: 'box',
        children: [
          { id: 'deployed', text: 'Deployed', url: '/app/apps?tab=deployed' },
          { id: 'catalog', text: 'Catalog', url: '/app/apps?tab=catalog' },
          { id: 'exposure', text: 'Exposure', url: '/app/apps?tab=exposure' },
        ],
      },
      { id: 'telemetry', text: 'Telemetry', url: '/app/telemetry',
        requiresOrganization: true,
        requiresDevices: true, icon: 'telemetry' },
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
        requiresOrganization: true,
        requiresDevices: true,
        icon: 'download',
        requires: ['assets.read'],
        children: [
          { id: 'assets', text: 'Assets', url: '/app/updates?tab=assets', requires: ['assets.read'] },
        ],
      },
      {
        id: 'alerts',
        text: 'Alerts',
        url: '/app/alerts',
        requiresOrganization: true,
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
        requiresOrganization: true,
        icon: 'logs',
        children: [
          { id: 'entries', text: 'Entries', url: '/app/logs?tab=entries' },
          { id: 'volume', text: 'Volume', url: '/app/logs?tab=volume' },
        ],
      },
      {
        id: 'terminal',
        text: 'Terminal',
        url: '/app/terminal',
        requiresOrganization: true,
        requiresDevices: true,
        icon: 'terminal',
        children: [
          { id: 'session', text: 'Session', url: '/app/terminal?tab=session' },
          { id: 'files', text: 'Files', url: '/app/terminal?tab=files' },
          { id: 'recordings', text: 'Recordings', url: '/app/terminal?tab=recordings' },
          { id: 'limits', text: 'Access & limits', url: '/app/terminal?tab=limits' },
          { id: 'guide', text: 'Guide', url: '/app/terminal/guides' },
        ],
      },
      {
        id: 'screens',
        text: 'Screens',
        url: '/app/launcher/screens',
        requiresOrganization: true,
        requiresDevices: true,
        icon: 'monitor',
        requires: ['devices.launcher.write'],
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
        requiresOrganization: true,
        icon: 'settings',

        children: [
          { id: 'provisioning', text: 'Provisioning', url: '/app/admin/provisioning' },
          { id: 'system', text: 'System', url: '/app/admin/system', requiresInstanceAdmin: true },
        ],
      },
      {
        id: 'permissions',
        text: 'Permissions',
        url: '/app/permissions',
        requiresOrganization: true,
        icon: 'permissions',
        requires: ['members.read'],
      },
      {
        id: 'users-and-access',
        text: 'Users and access',
        url: '/app/admin/users',
        requiresOrganization: true,
        icon: 'users',
        children: [
          { id: 'users', text: 'Users', url: '/app/admin/users' },
          { id: 'service-accounts', text: 'Service accounts', url: '/app/admin/service-accounts' },

          { id: 'instance-admins', text: 'Instance admins', url: '/app/admin/instance-admins', requiresInstanceAdmin: true },
        ],
      },
      {
        id: 'admin-sign-in-policy',
        text: 'Sign-in policy',
        url: '/app/admin/sign-in-policy',
        icon: 'log-in',
        requires: ['instance.read'],
      },
    ],
  },
  {
    id: 'marketing',
    label: 'Marketing',
    items: [
      {
        id: 'marketing-meta',
        text: 'Meta',
        url: '/app/marketing/meta/facebook',
        icon: 'globe',
        requiresOrganization: true,
        requires: ['marketing.read'],
        children: [
          {
            id: 'marketing-facebook',
            text: 'Facebook',
            url: '/app/marketing/meta/facebook',
            requires: ['marketing.read'],
          },
        ],
      },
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
  {
    id: 'account',
    label: 'Account',
    items: [
      { id: 'profile', text: 'Profile', url: '/app/profile', icon: 'user' },
      { id: 'authentication', text: 'Authentication', url: '/app/authentication', icon: 'log-in' },
    ],
  },
];
