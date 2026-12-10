import type {
  CommandRequest,
  CommandDispatchResult,
  CommandStatus,
  CommandRetryResult,
  CommandCancelResult,
  CommandPendingResult,
  CommandResponse,
  CommandHistoryResult,
  CommandHistoryEntry,
  CommandConfirmRequest,
  CommandConfirmResult,
} from '../../generated/vyzorixUpdateServerAPI.schemas';

export type {
  CommandRequest,
  CommandDispatchResult,
  CommandStatus,
  CommandRetryResult,
  CommandCancelResult,
  CommandPendingResult,
  CommandResponse,
  CommandHistoryResult,
  CommandHistoryEntry,
  CommandConfirmRequest,
  CommandConfirmResult,
};

export type PresetCommandType =
  | 'WAKE_UP_UPDATER'
  | 'CHECK_UPDATE'
  | 'SHELL_EXEC'
  | 'SHELL_STATUS'
  | 'SHELL_ENABLE'
  | 'SHELL_DISABLE';

export type CommandStatusType =
  | 'pending'
  | 'delivered'
  | 'completed'
  | 'failed'
  | 'cancelled';

export interface CommandParams {
  active?: boolean;
  level?: string;
  [key: string]: unknown;
}

export interface CommandResult {
  success: boolean;
  message?: string;
  output?: string;
  error?: string;
}

const VALID_PRESET_TYPES: PresetCommandType[] = [
  'WAKE_UP_UPDATER',
  'CHECK_UPDATE',
  'SHELL_EXEC',
  'SHELL_STATUS',
  'SHELL_ENABLE',
  'SHELL_DISABLE',
];

export function validatePresetCommandType(type: string): string | null {
  if (!type) return 'Command type is required';
  if (!VALID_PRESET_TYPES.includes(type as PresetCommandType)) return `Invalid preset command type: ${type}`;
  return null;
}

export function validatePresetCommandParams(_type: PresetCommandType, _params: CommandParams): string | null {
  return null;
}

export function validateSendCommand(imei: string, commandType: string, params?: CommandParams): { isValid: boolean; errors: Record<string, string[]> } {
  const errors: Record<string, string[]> = {};
  if (!/^\d{15}$/.test(imei)) errors.imei = ['IMEI must be 15 digits'];
  const typeError = validatePresetCommandType(commandType);
  if (typeError) errors.type = [typeError];
  if (!typeError) {
    const paramError = validatePresetCommandParams(commandType as PresetCommandType, params ?? {});
    if (paramError) errors.params = [paramError];
  }
  return { isValid: Object.keys(errors).length === 0, errors };
}

export function isCommandTerminal(status: string): boolean {
  return ['completed', 'failed', 'cancelled'].includes(status);
}

export interface Command {
  id: string;
  dispatchId: string;
  deviceId: string;
  command: string;
  status: CommandStatusType;
  failureReason: string;
  args: CommandParams;
  result?: CommandResult;
  createdAt: Date;
  updatedAt: Date;
  deliveredAt?: Date;
  completedAt?: Date;
}

export interface CommandListItem {
  id: string;
  dispatchId: string;
  deviceId: string;
  command: string;
  status: CommandStatusType;
  createdAt: Date;
}
