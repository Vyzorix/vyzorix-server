import type {
  HostedAppDetailResult,
  HostedAppDesired,
  HostedAppEnvResult,
  HostedAppEventsResult,
  HostedAppListResult,
  HostedAppLogsResult,
  HostedAppObserved,
  HostedAppSettings,
  HostedAppView,
} from '@vyzorix/api-client/generated/schemas';
import type {
  AppAction,
  AppArtifact,
  AppDetail,
  AppDesired,
  AppEnv,
  AppEvents,
  AppList,
  AppLogs,
  AppObserved,
  AppSettings,
  HostedApp,
} from '@/lib/apps/types';

function artifactFromWire(raw: NonNullable<NonNullable<HostedAppDesired['artifacts']>[number]>): AppArtifact {
  return {
    name: raw.name ?? '',
    sha256: raw.sha256,
    url: raw.url,
    arch: raw.arch,
    kind: raw.kind,
    size: raw.size,
  };
}

function desiredFromWire(raw: HostedAppDesired | undefined, fallbackName: string): AppDesired | undefined {
  if (!raw) return undefined;
  return {
    name: raw.name ?? fallbackName,
    dir: raw.dir,
    cmd: raw.cmd,
    expose: raw.expose,
    port: raw.port,
    autostart: raw.autostart ?? false,
    purge: raw.purge ?? false,
    envKeys: raw.envKeys ?? [],
    secrets: raw.secrets ?? [],
    artifacts: (raw.artifacts ?? []).map(artifactFromWire),
  };
}

function observedFromWire(raw: HostedAppObserved | undefined): AppObserved | undefined {
  if (!raw) return undefined;
  return {
    state: raw.state ?? 'unknown',
    startedAt: raw.startedAt,
    nextStartAt: raw.nextStartAt,
    restarts: raw.restarts ?? 0,
    port: raw.port,
    autostart: raw.autostart ?? false,
    exposure: raw.exposure
      ? {
          mode: raw.exposure.mode ?? 'not_exposed',
          bind: raw.exposure.bind,
          address: raw.exposure.address,
          tokenRequired: raw.exposure.tokenRequired ?? false,
        }
      : undefined,
    lastExit: raw.lastExit
      ? { kind: raw.lastExit.kind ?? '', at: raw.lastExit.at ?? 0, code: raw.lastExit.code ?? 0 }
      : undefined,
  };
}

export function appFromWire(raw: HostedAppView): HostedApp {
  const name = raw.name ?? '';
  return {
    name,
    desired: desiredFromWire(raw.desired, name),
    observed: observedFromWire(raw.observed),
    drift: raw.drift ? { state: raw.drift.state ?? 'unknown', detail: raw.drift.detail } : undefined,
    actions: raw.actions as AppAction[] | undefined,
  };
}

export function appListFromWire(raw: HostedAppListResult): AppList {
  return {
    deviceId: raw.deviceId ?? '',
    supervisor: raw.supervisor
      ? {
          reachable: raw.supervisor.reachable ?? false,
          version: raw.supervisor.version,
          redactionSpecVersion: raw.supervisor.redactionSpecVersion,
        }
      : undefined,
    apps: (raw.apps ?? []).map(appFromWire),
    configVersion: raw.configVersion ?? 0,
    observedAt: raw.observedAt ?? 0,
    stale: raw.stale ?? false,
  };
}

export function appDetailFromWire(raw: HostedAppDetailResult): AppDetail {
  return {
    app: raw.app ? appFromWire(raw.app) : { name: '', actions: [] },
    deviceId: raw.deviceId ?? '',
    configVersion: raw.configVersion ?? 0,
    observedAt: raw.observedAt ?? 0,
    stale: raw.stale ?? false,
  };
}

export function appLogsFromWire(raw: HostedAppLogsResult): AppLogs {
  return {
    app: raw.app ?? '',
    dispatchId: raw.dispatchId,
    status: raw.status,
    error: raw.error,
    output: raw.output,
    lines: raw.lines,
    redacted: raw.redacted ?? false,
    redactions: raw.redactions ?? 0,
    truncated: raw.truncated ?? false,
    observedAt: raw.observedAt,
  };
}

export function appEventsFromWire(raw: HostedAppEventsResult): AppEvents {
  return {
    app: raw.app ?? '',
    events: (raw.events ?? []).map((event) => ({
      id: event.id ?? '',
      app: event.app ?? raw.app ?? '',
      type: event.type ?? 'event',
      at: event.at ?? 0,
      actor: event.actor ?? 'system',
      actorId: event.actorId,
      detail: event.detail,
      dispatchId: event.dispatchId,
      exitKind: event.exitKind,
      exitCode: event.exitCode,
      pid: event.pid,
      nextStartAt: event.nextStartAt,
    })),
    nextBefore: raw.nextBefore,
    observedAt: raw.observedAt,
    status: raw.status,
    truncated: raw.truncated ?? false,
  };
}

export function appEnvFromWire(raw: HostedAppEnvResult): AppEnv {
  return {
    app: raw.app ?? '',
    vars: (raw.vars ?? []).map((variable) => ({
      key: variable.key ?? '',
      value: variable.value,
      secret: variable.secret ?? false,
      source: variable.source,
    })),
    redacted: raw.redacted,
    redactions: raw.redactions,
    status: raw.status,
  };
}

export function appSettingsFromWire(raw: HostedAppSettings): AppSettings {
  return {
    app: raw.app ?? '',
    envApplyMode: raw.envApplyMode ?? 'restart',
    envStepUpMode: raw.envStepUpMode ?? 'deploy_policy',
    defaults: raw.defaults
      ? {
          envApplyMode: raw.defaults.envApplyMode ?? 'restart',
          envStepUpMode: raw.defaults.envStepUpMode ?? 'deploy_policy',
        }
      : undefined,
    canEdit: raw.canEdit ?? true,
  };
}
