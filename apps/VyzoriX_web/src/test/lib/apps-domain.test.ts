import { describe, it, expect } from 'vitest';
import {
  defaultExposeMode,
  driftLabel,
  driftTone,
  envRowsFromVars,
  envVarsFromRows,
  eventSummary,
  exposureLabel,
  hasAction,
  isExposed,
  operationStatus,
  parseLogOutput,
  stateLabel,
  stateTone,
  validateEnvKey,
  validateEnvRows,
  validateEnvValue,
} from '@/lib/apps/domain';
import type { AppEnvDraftRow, AppEnvVar, AppEvent, HostedApp } from '@/lib/apps/types';

describe('env validation', () => {
  it('accepts shell-style names and rejects the rest', () => {
    expect(validateEnvKey('TZ')).toBeNull();
    expect(validateEnvKey('DATABASE_URL')).toBeNull();
    expect(validateEnvKey('_PRIVATE')).toBeNull();
    expect(validateEnvKey('')).not.toBeNull();
    expect(validateEnvKey('tz')).not.toBeNull();
    expect(validateEnvKey('1ABC')).not.toBeNull();
    expect(validateEnvKey('A-B')).not.toBeNull();
    expect(validateEnvKey('A B')).not.toBeNull();
    expect(validateEnvKey('A'.repeat(65))).not.toBeNull();
  });

  it('refuses values the signed config cannot carry', () => {
    expect(validateEnvValue('Europe/London')).toBeNull();
    expect(validateEnvValue('a b c')).toBeNull();
    expect(validateEnvValue('a"b')).not.toBeNull();
    expect(validateEnvValue('a\nb')).not.toBeNull();
    expect(validateEnvValue('x'.repeat(8 * 1024 + 1))).not.toBeNull();
  });

  it('detects duplicate and invalid rows', () => {
    const rows: AppEnvDraftRow[] = [
      { key: 'TZ', value: 'UTC' },
      { key: 'TZ', value: 'Europe/London' },
      { key: 'bad', value: 'x' },
      { key: '', value: '' },
    ];
    const errors = validateEnvRows(rows);
    expect(errors.some((error) => error.index === 1 && error.field === 'key')).toBe(true);
    expect(errors.some((error) => error.index === 2 && error.field === 'key')).toBe(true);
    expect(errors.some((error) => error.index === 3)).toBe(false);
  });

  it('converts between wire vars and editable rows, dropping secrets', () => {
    const vars: AppEnvVar[] = [
      { key: 'TZ', value: 'UTC', secret: false },
      { key: 'API_KEY', secret: true },
      { key: 'LANG', value: 'C', secret: false },
    ];
    const rows = envRowsFromVars(vars);
    expect(rows.map((row) => row.key)).toEqual(['LANG', 'TZ']);
    expect(rows.every((row) => row.originalKey === row.key)).toBe(true);

    expect(envVarsFromRows([{ key: ' A ', value: '1' }, { key: '', value: '2' }])).toEqual([
      { key: 'A', value: '1' },
    ]);
  });
});

describe('app presentation helpers', () => {
  it('maps states to labels and tones', () => {
    expect(stateLabel('running')).toBe('Running');
    expect(stateTone('running')).toBe('success');
    expect(stateTone('backoff')).toBe('danger');
    expect(stateTone('stopped')).toBe('neutral');
    expect(stateLabel(undefined)).toBe('Unknown');
  });

  it('maps drift states to labels and tones', () => {
    expect(driftLabel('in_sync')).toBe('In sync');
    expect(driftTone('in_sync')).toBe('success');
    expect(driftTone('app_changed')).toBe('danger');
    expect(driftTone(undefined)).toBe('neutral');
  });

  it('reads exposure only when a mode is set', () => {
    expect(isExposed({ state: 'running', restarts: 0, autostart: true })).toBe(false);
    expect(
      isExposed({
        state: 'running',
        restarts: 0,
        autostart: true,
        exposure: { mode: 'loopback', tokenRequired: false },
      }),
    ).toBe(true);
    expect(exposureLabel({ mode: 'lan', bind: 'lan', address: '10.0.2.15:3000', tokenRequired: true })).toContain(
      'lan',
    );
    expect(exposureLabel(undefined)).toBe('Not exposed');
  });

  it('gates an action on the server-provided action list', () => {
    const app: HostedApp = { name: 'demo', actions: ['start', 'logs', 'expose'] };
    expect(hasAction(app, 'start')).toBe(true);
    expect(hasAction(app, 'stop')).toBe(false);
    expect(hasAction(undefined, 'start')).toBe(false);
  });

  it('defaults the exposure bind', () => {
    expect(defaultExposeMode('lan')).toBe('lan');
    expect(defaultExposeMode('loopback')).toBe('loopback');
    expect(defaultExposeMode(undefined)).toBe('loopback');
  });

  it('splits log output and summarizes events', () => {
    expect(parseLogOutput('a\r\nb\nc')).toEqual(['a', 'b', 'c']);
    expect(parseLogOutput(undefined)).toEqual([]);

    const event: AppEvent = {
      id: '1',
      app: 'demo',
      type: 'exited',
      at: 1,
      actor: 'system',
      exitKind: 'crash',
      exitCode: 2,
      detail: 'oom',
    };
    expect(eventSummary(event)).toContain('crash');
    expect(eventSummary(event)).toContain('exit 2');
  });

  it('normalizes operation status', () => {
    expect(operationStatus('completed')).toBe('completed');
    expect(operationStatus('failed')).toBe('failed');
    expect(operationStatus('pending')).toBe('pending');
    expect(operationStatus(undefined)).toBe('pending');
  });
});
