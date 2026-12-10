export type AppAction =
  | 'start'
  | 'stop'
  | 'restart'
  | 'expose'
  | 'unexpose'
  | 'logs'
  | 'events';

export type AppBind = 'loopback' | 'lan';

export type EnvApplyMode = 'restart' | 'save_only';
export type EnvStepUpMode = 'always' | 'deploy_policy';

export interface AppArtifact {
  name: string;
  sha256?: string;
  url?: string;
  arch?: string;
  kind?: string;
  size?: number;
}

export interface AppDesired {
  name: string;
  dir?: string;
  cmd?: string;
  expose?: string;
  port?: number;
  autostart: boolean;
  purge: boolean;
  envKeys: string[];
  secrets: string[];
  artifacts: AppArtifact[];
}

export interface AppExit {
  kind: string;
  at: number;
  code: number;
}

export interface AppExposure {
  mode: string;
  bind?: string;
  address?: string;
  tokenRequired: boolean;
}

export interface AppObserved {
  state: string;
  startedAt?: number;
  nextStartAt?: number;
  restarts: number;
  port?: number;
  autostart: boolean;
  exposure?: AppExposure;
  lastExit?: AppExit;
}

export interface AppDrift {
  state: string;
  detail?: string;
}

export interface HostedApp {
  name: string;
  desired?: AppDesired;
  observed?: AppObserved;
  drift?: AppDrift;
  actions?: AppAction[];
}

export interface AppSupervisor {
  reachable: boolean;
  version?: string;
  redactionSpecVersion?: number;
}

export interface AppList {
  deviceId: string;
  supervisor?: AppSupervisor;
  apps: HostedApp[];
  configVersion: number;
  observedAt: number;
  stale: boolean;
}

export interface AppDetail {
  app: HostedApp;
  deviceId: string;
  configVersion: number;
  observedAt: number;
  stale: boolean;
}

export interface AppLogs {
  app: string;
  dispatchId?: string;
  status?: string;
  error?: string;
  output?: string;
  lines?: number;
  redacted?: boolean;
  redactions?: number;
  truncated?: boolean;
  observedAt?: number;
}

export interface AppEvent {
  id: string;
  app: string;
  type: string;
  at: number;
  actor: string;
  actorId?: string;
  detail?: string;
  dispatchId?: string;
  exitKind?: string;
  exitCode?: number;
  pid?: number;
  nextStartAt?: number;
}

export interface AppEvents {
  app: string;
  events: AppEvent[];
  nextBefore?: string;
  observedAt?: number;
  status?: string;
  truncated?: boolean;
}

export interface AppEnvVar {
  key: string;
  value?: string;
  secret: boolean;
  source?: string;
}

export interface AppEnv {
  app: string;
  vars: AppEnvVar[];
  redacted?: boolean;
  redactions?: number;
  status?: string;
}

export interface AppSettingsDefaults {
  envApplyMode: EnvApplyMode | string;
  envStepUpMode: EnvStepUpMode | string;
}

export interface AppSettings {
  app: string;
  envApplyMode: EnvApplyMode | string;
  envStepUpMode: EnvStepUpMode | string;
  defaults?: AppSettingsDefaults;
  canEdit: boolean;
}

export interface AppControlResult {
  app: string;
  command: string;
  dispatchId?: string;
  status?: string;
  delivery?: string;
}

export interface AppExposeResult {
  app: string;
  dispatchId?: string;
  status?: string;
  mode?: string;
  bind?: string;
  address?: string;
  token?: string;
  tokenRequired?: boolean;
}

export interface AppEnvWriteResult {
  app: string;
  dispatchId?: string;
  status?: string;
  applied: boolean;
  restarted: boolean;
}

export interface AppEnvDraftRow {
  key: string;
  value: string;
  originalKey?: string;
}

export type OperationStatus = 'pending' | 'completed' | 'failed';

export interface AppOperation {
  action: AppAction | 'refresh' | 'env' | 'settings';
  app?: string;
  dispatchId?: string;
  status: OperationStatus;
  message?: string;
}
