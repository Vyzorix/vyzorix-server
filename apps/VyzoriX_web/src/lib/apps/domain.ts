import type {
  AppAction,
  AppEnvDraftRow,
  AppEnvVar,
  AppEvent,
  AppExposure,
  AppObserved,
  HostedApp,
  OperationStatus,
} from './types';

export const ENV_KEY_PATTERN = /^[A-Z_][A-Z0-9_]*$/;
export const MAX_ENV_KEY_LENGTH = 64;
export const MAX_ENV_VALUE_LENGTH = 8 * 1024;

export type Tone = 'success' | 'warning' | 'danger' | 'neutral' | 'info';

const RUNNING_STATES = new Set(['running', 'started', 'up']);
const STOPPED_STATES = new Set(['stopped', 'exited', 'not_started', 'idle']);
const BACKOFF_STATES = new Set(['backoff', 'failed', 'crashed', 'error']);

export function normalizeState(state: string | undefined): string {
  return (state ?? '').trim().toLowerCase() || 'unknown';
}

export function stateLabel(state: string | undefined): string {
  const value = normalizeState(state);
  switch (value) {
    case 'running':
      return 'Running';
    case 'stopped':
      return 'Stopped';
    case 'backoff':
      return 'Backing off';
    case 'starting':
      return 'Starting';
    case 'exited':
      return 'Exited';
    case 'unknown':
      return 'Unknown';
    default:
      return value.replace(/_/g, ' ');
  }
}

export function stateTone(state: string | undefined): Tone {
  const value = normalizeState(state);
  if (RUNNING_STATES.has(value)) return 'success';
  if (BACKOFF_STATES.has(value)) return 'danger';
  if (STOPPED_STATES.has(value)) return 'neutral';
  if (value === 'starting') return 'info';
  return 'neutral';
}

export function stateColorIndex(state: string | undefined): number {
  switch (stateTone(state)) {
    case 'success':
      return 3;
    case 'danger':
      return 5;
    case 'info':
      return 1;
    case 'warning':
      return 4;
    default:
      return 0;
  }
}

export function driftLabel(state: string | undefined): string {
  switch ((state ?? '').trim()) {
    case 'in_sync':
      return 'In sync';
    case 'behind':
      return 'Behind';
    case 'ahead':
      return 'Ahead';
    case 'app_changed':
      return 'App changed';
    case 'unknown':
      return 'Unknown';
    default:
      return (state ?? '').trim() || 'Unknown';
  }
}

export function driftTone(state: string | undefined): Tone {
  switch ((state ?? '').trim()) {
    case 'in_sync':
      return 'success';
    case 'behind':
    case 'ahead':
      return 'warning';
    case 'app_changed':
      return 'danger';
    default:
      return 'neutral';
  }
}

export function driftColorIndex(state: string | undefined): number {
  switch (driftTone(state)) {
    case 'success':
      return 3;
    case 'warning':
      return 4;
    case 'danger':
      return 5;
    default:
      return 0;
  }
}

export function hasAction(app: HostedApp | undefined, action: AppAction): boolean {
  return Boolean(app?.actions?.includes(action));
}

export function actionLabel(action: AppAction | 'refresh' | 'env' | 'settings'): string {
  switch (action) {
    case 'start':
      return 'Start';
    case 'stop':
      return 'Stop';
    case 'restart':
      return 'Restart';
    case 'expose':
      return 'Expose';
    case 'unexpose':
      return 'Unexpose';
    case 'logs':
      return 'Logs';
    case 'events':
      return 'Events';
    case 'refresh':
      return 'Refresh';
    case 'env':
      return 'Save environment';
    case 'settings':
      return 'Save settings';
    default:
      return action;
  }
}

export function isTerminalStatus(status: string | undefined): boolean {
  const value = (status ?? '').trim().toLowerCase();
  return value === 'completed' || value === 'failed';
}

export function operationStatus(status: OperationStatus | string | undefined): OperationStatus {
  const value = (status ?? '').trim().toLowerCase();
  if (value === 'completed' || value === 'success') return 'completed';
  if (value === 'failed' || value === 'error') return 'failed';
  return 'pending';
}

export function validateEnvKey(key: string): string | null {
  const trimmed = key.trim();
  if (trimmed === '') return 'Enter a name.';
  if (trimmed.length > MAX_ENV_KEY_LENGTH) return `Names are at most ${MAX_ENV_KEY_LENGTH} characters.`;
  if (!ENV_KEY_PATTERN.test(trimmed)) {
    return 'Use uppercase letters, digits and underscores; start with a letter or underscore.';
  }
  return null;
}

export function validateEnvValue(value: string): string | null {
  if (value.length > MAX_ENV_VALUE_LENGTH) return 'Values are at most 8 KiB.';

  if (/["\n\r]/.test(value)) return 'Values cannot contain quotes or newlines.';
  return null;
}

export function envRowsFromVars(vars: readonly AppEnvVar[]): AppEnvDraftRow[] {
  return vars
    .filter((variable) => !variable.secret)
    .map((variable) => ({
      key: variable.key,
      value: variable.value ?? '',
      originalKey: variable.key,
    }))
    .sort((a, b) => a.key.localeCompare(b.key));
}

export function envVarsFromRows(rows: readonly AppEnvDraftRow[]): { key: string; value: string }[] {
  return rows
    .map((row) => ({ key: row.key.trim(), value: row.value }))
    .filter((row) => row.key !== '');
}

export function parseLogOutput(output: string | undefined): string[] {
  if (!output) return [];
  return output.replace(/\r\n/g, '\n').split('\n');
}

export function eventSummary(event: AppEvent): string {
  const parts = [event.type || 'event'];
  if (event.exitKind) parts.push(event.exitKind);
  if (typeof event.exitCode === 'number' && event.exitCode !== 0) parts.push(`exit ${event.exitCode}`);
  if (event.detail) parts.push(event.detail);
  return parts.join(' · ');
}

export function exposureLabel(exposure: AppExposure | undefined): string {
  if (!exposure || !exposure.mode || exposure.mode === 'not_exposed') return 'Not exposed';
  const bind = exposure.bind ? ` (${exposure.bind})` : '';
  const address = exposure.address ? ` · ${exposure.address}` : '';
  return `${exposure.mode}${bind}${address}`;
}

export function isExposed(observed: AppObserved | undefined): boolean {
  const mode = observed?.exposure?.mode;
  return typeof mode === 'string' && mode !== '' && mode !== 'not_exposed';
}

export function defaultBind(observed: AppObserved | undefined): 'loopback' | 'lan' {
  return observed?.exposure?.bind === 'lan' ? 'lan' : 'loopback';
}

export function defaultExposeMode(desiredExpose: string | undefined): 'loopback' | 'lan' {
  return desiredExpose === 'lan' ? 'lan' : 'loopback';
}

export interface EnvDraftError {
  index: number;
  field: 'key' | 'value';
  message: string;
}

export function validateEnvRows(rows: readonly AppEnvDraftRow[]): EnvDraftError[] {
  const errors: EnvDraftError[] = [];
  const seen = new Set<string>();

  rows.forEach((row, index) => {
    if (row.key.trim() === '' && row.value === '') return;
    const keyError = validateEnvKey(row.key);
    if (keyError) {
      errors.push({ index, field: 'key', message: keyError });
      return;
    }
    const key = row.key.trim();
    if (seen.has(key)) {
      errors.push({ index, field: 'key', message: 'This name is used twice.' });
    }
    seen.add(key);
    const valueError = validateEnvValue(row.value);
    if (valueError) errors.push({ index, field: 'value', message: valueError });
  });

  return errors;
}
