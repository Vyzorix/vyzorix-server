import { postDevicesImeiCommandConfirm } from '@/generated-rq/commands/device-commands';

export async function requestTerminalConfirmation(deviceId: string): Promise<string | null> {
  const result = await postDevicesImeiCommandConfirm(deviceId, { command: 'PTY_SESSION_OPEN' });

  if (!result.confirmation_required) return null;
  if (!result.confirmation_token) {
    throw new Error('The server required confirmation but issued no token.');
  }

  return result.confirmation_token;
}
