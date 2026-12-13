import { useEffect } from 'react';
import { useCurrentOrganizationId } from '@/hooks/_shared/use-current-context';
import { useLocalStore } from '@/hooks/_shared/use-local-store';
import {
  writeMarketingComments,
  writeMarketingSnapshot,
  type MarketingCommentSnapshot,
  type MarketingSnapshot,
} from '@/lib/marketing/marketing-cache';

export function useMarketingLocalSync(snapshot: MarketingSnapshot): void {
  const store = useLocalStore();
  const organizationId = useCurrentOrganizationId();

  const { connection, overview, posts, feed } = snapshot;

  useEffect(() => {
    void writeMarketingSnapshot(store, organizationId, { connection, overview, posts, feed });
  }, [store, organizationId, connection, overview, posts, feed]);
}

export function useMarketingCommentsLocalSync(
  postId: string,
  comments: MarketingCommentSnapshot[] | undefined,
): void {
  const store = useLocalStore();
  const organizationId = useCurrentOrganizationId();

  useEffect(() => {
    void writeMarketingComments(store, organizationId, postId, comments);
  }, [store, organizationId, postId, comments]);
}
