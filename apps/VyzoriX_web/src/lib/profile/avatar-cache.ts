import type { LocalStoreRepository } from '@/lib/local-store';

const TABLE = 'avatars';

export async function rememberAvatar(
  store: LocalStoreRepository,
  userId: string,
  url: string,
): Promise<void> {
  if (!userId || !url) return;
  await store.upsert(TABLE, [{ user_id: userId, url, updated_at: Date.now() }]);
}

export async function readAvatar(
  store: LocalStoreRepository,
  userId: string,
): Promise<string | null> {
  if (!userId) return null;

  const rows = await store.select<{ url?: string }>(TABLE, {
    where: { user_id: userId },
    limit: 1,
  });

  const url = rows[0]?.url;
  return typeof url === 'string' && url !== '' ? url : null;
}
