const DEFAULT_SCHEMA_VERSION = 7;

function readSchemaVersion(): number {
  const raw = import.meta.env.VITE_LOCAL_STORE_SCHEMA_VERSION;
  if (raw === undefined || raw === '') return DEFAULT_SCHEMA_VERSION;

  const parsed = Number(raw);
  if (!Number.isInteger(parsed) || parsed <= 0) return DEFAULT_SCHEMA_VERSION;

  return parsed;
}

export const LOCAL_STORE_SCHEMA_VERSION = readSchemaVersion();

export const META_TABLE = '_meta';

export interface TableDefinition {
  name: string;

  pk: string;
  columns: string[];

  indexes?: string[];

  bounded?: boolean;

  ageColumn?: string;
}

export const TABLES: TableDefinition[] = [
  {
    name: 'devices',
    pk: 'id',
    columns: ['id', 'organization_id', 'name', 'online', 'tier', 'fetched_at'],
    indexes: ['organization_id'],
  },
  {
    name: 'alerts',
    pk: 'id',
    columns: ['id', 'organization_id', 'enabled', 'fetched_at'],
    indexes: ['organization_id'],
  },
  {
    name: 'contact_points',
    pk: 'id',
    columns: ['id', 'organization_id', 'fetched_at'],
    indexes: ['organization_id'],
  },
  {
    name: 'logs',
    pk: 'id',
    columns: ['id', 'device_id', 'organization_id', 'at', 'fetched_at'],
    indexes: ['device_id', 'at'],
    bounded: true,
    ageColumn: 'at',
  },
  {
    name: 'telemetry',
    pk: 'id',
    columns: ['id', 'device_id', 'organization_id', 'at', 'fetched_at'],
    indexes: ['device_id', 'at'],
    bounded: true,
    ageColumn: 'at',
  },
  {
    name: 'events',
    pk: 'id',
    columns: ['id', 'device_id', 'organization_id', 'at', 'fetched_at'],
    indexes: ['device_id', 'at'],
    bounded: true,
    ageColumn: 'at',
  },
  {
    name: 'command_history',
    pk: 'id',
    columns: ['id', 'device_id', 'organization_id', 'at', 'fetched_at'],
    indexes: ['device_id', 'at'],
    bounded: true,
    ageColumn: 'at',
  },
  {

    name: 'user_prefs',
    pk: 'user_id',
    columns: ['user_id', 'theme', 'updated_at'],
  },
  {

    name: 'provisioning_tree',
    pk: 'key',
    columns: ['key', 'repository_id', 'dir', 'organization_id', 'fetched_at'],
    indexes: ['repository_id'],
  },
  {

    name: 'provisioning_file',
    pk: 'key',
    columns: ['key', 'repository_id', 'path', 'organization_id', 'fetched_at'],
    indexes: ['repository_id'],
  },
  {

    name: 'provisioning_resources',
    pk: 'key',
    columns: ['key', 'repository_id', 'organization_id', 'fetched_at'],
    indexes: ['repository_id'],
  },
  {

    name: 'provisioning_history',
    pk: 'key',
    columns: ['key', 'repository_id', 'organization_id', 'fetched_at'],
    indexes: ['repository_id'],
  },
  {

    name: 'org_policy',
    pk: 'organization_id',
    columns: ['organization_id', 'fetched_at'],
  },
  {
    name: 'permission_catalog',
    pk: 'organization_id',
    columns: ['organization_id', 'fetched_at'],
  },
  {
    name: 'permission_actions',
    pk: 'key',
    columns: ['key', 'organization_id', 'action', 'scope', 'access', 'fetched_at'],
    indexes: ['organization_id'],
  },
  {
    name: 'permission_roles',
    pk: 'key',
    columns: ['key', 'organization_id', 'role', 'rank', 'fetched_at'],
    indexes: ['organization_id'],
  },
  {
    name: 'permission_role_defaults',
    pk: 'key',
    columns: ['key', 'organization_id', 'role', 'action', 'scope', 'fetched_at'],
    indexes: ['organization_id'],
  },
  {
    name: 'permission_action_sets',
    pk: 'key',
    columns: ['key', 'organization_id', 'set_action', 'fetched_at'],
    indexes: ['organization_id'],
  },
  {
    name: 'permission_members',
    pk: 'key',
    columns: ['key', 'organization_id', 'user_id', 'role', 'status', 'fetched_at'],
    indexes: ['organization_id'],
  },
  {
    name: 'permission_elevations',
    pk: 'id',
    columns: ['id', 'organization_id', 'user_id', 'action', 'scope', 'expires_at', 'revoked_at', 'delegable', 'fetched_at'],
    indexes: ['organization_id', 'user_id'],
  },
  {
    name: 'organizations',
    pk: 'id',
    columns: ['id', 'name', 'role', 'fetched_at'],
  },
  {
    name: 'members',
    pk: 'key',
    columns: ['key', 'organization_id', 'user_id', 'role', 'status', 'fetched_at'],
    indexes: ['organization_id'],
  },
  {
    name: 'invitations',
    pk: 'key',
    columns: ['key', 'organization_id', 'email', 'status', 'fetched_at'],
    indexes: ['organization_id'],
  },
  {
    name: 'updates',
    pk: 'key',
    columns: ['key', 'version', 'channel', 'fetched_at'],
  },
  {
    name: 'apps',
    pk: 'key',
    columns: ['key', 'organization_id', 'device_id', 'name', 'fetched_at'],
    indexes: ['organization_id', 'device_id'],
  },
  {
    name: 'notifications',
    pk: 'id',
    columns: ['id', 'organization_id', 'read', 'at', 'fetched_at'],
    indexes: ['organization_id', 'at'],
    bounded: true,
    ageColumn: 'at',
  },
  {
    name: 'audit_log',
    pk: 'id',
    columns: ['id', 'organization_id', 'at', 'fetched_at'],
    indexes: ['organization_id', 'at'],
    bounded: true,
    ageColumn: 'at',
  },
  {
    name: 'sessions',
    pk: 'id',
    columns: ['id', 'user_id', 'at', 'fetched_at'],
    indexes: ['user_id'],
    bounded: true,
    ageColumn: 'at',
  },
  {
    name: 'config_versions',
    pk: 'key',
    columns: ['key', 'organization_id', 'device_id', 'fetched_at'],
    indexes: ['organization_id', 'device_id'],
  },
  {
    name: 'legal_documents',
    pk: 'key',
    columns: ['key', 'kind', 'version', 'fetched_at'],
  },
  {
    name: 'device_details',
    pk: 'id',
    columns: ['id', 'organization_id', 'fetched_at'],
    indexes: ['organization_id'],
  },
  {
    name: 'telemetry_latest',
    pk: 'device_id',
    columns: ['device_id', 'organization_id', 'at', 'fetched_at'],
    indexes: ['organization_id', 'at'],
    bounded: true,
    ageColumn: 'at',
  },
  {
    name: 'query_cache',
    pk: 'key',
    columns: ['key', 'url', 'updated_at'],
    indexes: ['url'],
    bounded: true,
    ageColumn: 'updated_at',
  },
  {
    name: 'terminal_output',
    pk: 'session_id',
    columns: ['session_id', 'updated_at'],
    bounded: true,
    ageColumn: 'updated_at',
  },
  {
    name: 'container_fs',
    pk: 'key',
    columns: ['key', 'device_id', 'path', 'kind', 'updated_at'],
    indexes: ['device_id', 'path'],
    bounded: true,
    ageColumn: 'updated_at',
  },
  {
    name: 'avatars',
    pk: 'user_id',
    columns: ['user_id', 'updated_at'],
    bounded: true,
    ageColumn: 'updated_at',
  },
  {
    name: 'marketing_connection',
    pk: 'organization_id',
    columns: ['organization_id', 'page_id', 'page_name', 'status', 'connected', 'fetched_at'],
  },
  {
    name: 'marketing_overview',
    pk: 'organization_id',
    columns: ['organization_id', 'followers_count', 'likes_count', 'post_count', 'fetched_at'],
  },
  {
    name: 'marketing_posts',
    pk: 'id',
    columns: ['id', 'organization_id', 'status', 'scheduled_at', 'facebook_post_id', 'fetched_at'],
    indexes: ['organization_id', 'scheduled_at'],
  },
  {
    name: 'marketing_feed',
    pk: 'id',
    columns: ['id', 'organization_id', 'created_time', 'likes', 'comments', 'shares', 'fetched_at'],
    indexes: ['organization_id', 'created_time'],
    bounded: true,
    ageColumn: 'created_time',
  },
  {
    name: 'marketing_comments',
    pk: 'id',
    columns: ['id', 'organization_id', 'post_id', 'created_time', 'like_count', 'fetched_at'],
    indexes: ['organization_id', 'post_id'],
    bounded: true,
    ageColumn: 'created_time',
  },
];

export const BOUNDED_WINDOW_DAYS = 7;

export function createTableSql(table: TableDefinition): string {
  const columns = table.columns.map((c) => (c === table.pk ? `"${c}" PRIMARY KEY` : `"${c}"`)).join(', ');
  return `CREATE TABLE IF NOT EXISTS "${table.name}" (
    ${columns},
    payload TEXT NOT NULL
  )`;
}

export function createIndexSql(table: TableDefinition, column: string): string {
  return `CREATE INDEX IF NOT EXISTS "idx_${table.name}_${column}" ON "${table.name}" ("${column}")`;
}

export function createMetaTableSql(): string {
  return `CREATE TABLE IF NOT EXISTS "${META_TABLE}" (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
  )`;
}

export function schemaStatements(): string[] {
  const statements = [createMetaTableSql()];

  for (const table of TABLES) {
    statements.push(createTableSql(table));
    statements.push(createIndexSql(table, table.pk));
    for (const column of table.indexes ?? []) {
      statements.push(createIndexSql(table, column));
    }
  }

  return statements;
}

export function tableDefinition(name: string): TableDefinition | undefined {
  return TABLES.find((t) => t.name === name);
}
