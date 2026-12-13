import type { LocalStoreRepository } from '@/lib/local-store';
import type { FsList } from '@/hooks/files/use-files';

const TABLE = 'container_fs';

function keyFor(deviceId: string, path: string): string {
  return `${deviceId}:${path}`;
}

export async function readCachedDirectory(
  store: LocalStoreRepository,
  deviceId: string,
  path: string,
): Promise<FsList | null> {
  const rows = await store.select<{ listing?: FsList }>(TABLE, {
    where: { key: keyFor(deviceId, path) },
    limit: 1,
  });

  const listing = rows[0]?.listing;
  if (!listing || !Array.isArray(listing.entries)) return null;

  return listing;
}

export async function writeCachedDirectory(
  store: LocalStoreRepository,
  deviceId: string,
  path: string,
  listing: FsList,
): Promise<void> {
  await store.upsert(TABLE, [
    {
      key: keyFor(deviceId, path),
      device_id: deviceId,
      path,
      kind: 'list',
      updated_at: Date.now(),
      listing,
    },
  ]);
}
