import { localRequest } from '@/lib/terminal/local-mode';

export async function localApi<T>(
  deviceId: string,
  api: string,
  args: Record<string, string> = {},
): Promise<T> {
  return localRequest<T>(`/v1/dashboard/device/${encodeURIComponent(deviceId)}/api`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ api, args }),
  });
}
