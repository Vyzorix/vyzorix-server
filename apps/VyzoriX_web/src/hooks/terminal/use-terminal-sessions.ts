import {
  deleteDashboardDeviceImeiTerminalSessionsSessionId,
  getDashboardDeviceImeiTerminalSessions,
} from '@/generated-rq/terminal/terminal';
import type { TerminalSessionInfo } from '@vyzorix/api-client/generated/schemas';

export interface PtySessionInfo {
  sessionId: string;
  deviceId: string;
  userId: string;
  openedAt: number;
  expiresAt: number;
  lastSeenAt: number;
  recording: boolean;
}

function normalize(item: TerminalSessionInfo): PtySessionInfo {
  return {
    sessionId: item.sessionId ?? '',
    deviceId: item.deviceId ?? '',
    userId: item.userId ?? '',
    openedAt: item.openedAt ?? 0,
    expiresAt: item.expiresAt ?? 0,
    lastSeenAt: item.lastSeenAt ?? 0,
    recording: item.recording ?? false,
  };
}

export async function listPtySessions(deviceId: string): Promise<PtySessionInfo[]> {
  const result = await getDashboardDeviceImeiTerminalSessions(deviceId);

  return (result.sessions ?? []).map(normalize).filter((session) => session.sessionId !== '');
}

export async function closePtySession(deviceId: string, sessionId: string): Promise<void> {
  await deleteDashboardDeviceImeiTerminalSessionsSessionId(deviceId, sessionId);
}
