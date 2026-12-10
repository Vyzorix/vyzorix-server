import type { TerminalRecording } from '@vyzorix/api-client/generated/schemas';
import {
  getGetDashboardDeviceImeiRecordingsSessionIdUrl,
  useGetDashboardDeviceImeiRecordings,
} from '@/generated-rq/terminal/terminal';

export function useRecordings(deviceId: string) {
  return useGetDashboardDeviceImeiRecordings(deviceId, {
    query: { refetchInterval: 5000, retry: false },
  });
}

export type Recording = TerminalRecording;

const API_BASE = (import.meta.env.VITE_API_URL as string | undefined) ?? '/api';

export function recordingUrl(deviceId: string, sessionId: string): string {
  return `${API_BASE}/v1${getGetDashboardDeviceImeiRecordingsSessionIdUrl(deviceId, sessionId)}`;
}
