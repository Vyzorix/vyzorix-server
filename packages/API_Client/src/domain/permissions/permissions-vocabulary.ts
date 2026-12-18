export const PERMISSION_ROLES = ['guest', 'viewer', 'operator', 'admin', 'super_admin'] as const;
export type PermissionRole = (typeof PERMISSION_ROLES)[number];

export const PERMISSION_SCOPES = ['devices', 'org', 'updates', 'assets', 'telemetry', 'diagnostics'] as const;
export type PermissionScope = (typeof PERMISSION_SCOPES)[number];

export const PERMISSION_ACTIONS = [
  'alerts.delete',
  'alerts.read',
  'alerts.write',
  'annotations.delete',
  'annotations.read',
  'annotations.write',
  'assets.read',
  'assets.write',
  'audit.read',
  'chat.delete',
  'chat.read',
  'chat.write',
  'devices.assignment.delete',
  'devices.assignment.read',
  'devices.assignment.write',
  'devices.commands.delete',
  'devices.commands.read',
  'devices.commands.write',
  'devices.delete',
  'devices.diagnostics.delete',
  'devices.diagnostics.read',
  'devices.diagnostics.write',
  'devices.launcher.read',
  'devices.launcher.write',
  'devices.logs.delete',
  'devices.logs.read',
  'devices.logs.write',
  'devices.notifications.delete',
  'devices.notifications.read',
  'devices.notifications.write',
  'devices.read',
  'devices.settings.delete',
  'devices.settings.read',
  'devices.settings.write',
  'devices.shell.delete',
  'devices.shell.read',
  'devices.shell.write',
  'devices.telemetry.delete',
  'devices.telemetry.read',
  'devices.telemetry.write',
  'devices.usb.delete',
  'devices.usb.read',
  'devices.usb.write',
  'devices.write',
  'hosted_apps.read',
  'hosted_apps.write',
  'marketing.delete',
  'marketing.read',
  'marketing.write',
  'members.delete',
  'members.read',
  'members.write',
  'provisioning.delete',
  'provisioning.read',
  'provisioning.write',
  'service_accounts.delete',
  'service_accounts.read',
  'service_accounts.write',
  'settings.delete',
  'settings.read',
  'settings.write',
  'updates.delete',
  'updates.read',
  'updates.write',
] as const;
export type PermissionActionName = (typeof PERMISSION_ACTIONS)[number];

// Grant sets are resource families, not verbs. A set is exactly the levels the
// resource has — read, write, delete — so there is no `.manage` entry.
export const ACTION_SETS = [
  'alerts',
  'annotations',
  'assets',
  'audit',
  'chat',
  'devices',
  'devices.assignment',
  'devices.commands',
  'devices.diagnostics',
  'devices.launcher',
  'devices.logs',
  'devices.notifications',
  'devices.settings',
  'devices.shell',
  'devices.telemetry',
  'devices.usb',
  'hosted_apps',
  'marketing',
  'members',
  'provisioning',
  'service_accounts',
  'settings',
  'updates',
] as const;
export type PermissionActionSetName = (typeof ACTION_SETS)[number];

export const ACCESS_AUDIT_ACTIONS = [
  'member_invited',
  'member_joined',
  'member_removed',
  'member_reinstated',
  'member_role_changed',
  'member_suspended',
  'org_policy_changed',
  'org_preference_changed',
  'org_preference_enforcement_changed',
] as const;
export type AccessAuditActionName = (typeof ACCESS_AUDIT_ACTIONS)[number];

export const PERMISSION_ACTION_GROUPS = ['devices', 'org', 'updates', 'telemetry', 'diagnostics'] as const;

export function roleLabelKey(role: string): string {
  return `permissions.role.${role}`;
}

export function scopeLabelKey(scope: string): string {
  return `permissions.scope.${scope}`;
}

export function actionLabelKey(action: string): string {
  return `permissions.action.${action}`;
}

export function actionSetLabelKey(action: string): string {
  return `permissions.actionSet.${action}`;
}

export function auditActionLabelKey(action: string): string {
  return `permissions.audit.action.${action}`;
}

export function isAuditAction(value: string): value is AccessAuditActionName {
  return (ACCESS_AUDIT_ACTIONS as readonly string[]).includes(value);
}
