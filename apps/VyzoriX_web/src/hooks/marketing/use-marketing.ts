import { useQueryClient } from '@tanstack/react-query';
import {
  getGetMarketingFacebookPostsQueryKey,
  getGetMarketingFacebookQueryKey,
  useDeleteMarketingFacebook,
  useDeleteMarketingFacebookPostsId,
  useGetMarketingFacebook,
  useGetMarketingFacebookPosts,
  usePatchMarketingFacebookPostsId,
  usePostMarketingFacebookPosts,
  usePostMarketingFacebookPostsIdPostNow,
  usePostMarketingFacebookTest,
  usePutMarketingFacebook,
} from '@/generated-rq/marketing/marketing-facebook';

export type {
  MarketingConnection,
  MarketingConnectionRequest,
  MarketingConnectionTestResult,
  MarketingPost,
  MarketingPostRequest,
  MarketingPostUpdateRequest,
} from '@vyzorix/api-client';

function useInvalidateMarketing() {
  const queryClient = useQueryClient();

  return () => {
    void queryClient.invalidateQueries({ queryKey: getGetMarketingFacebookQueryKey() });
    void queryClient.invalidateQueries({ queryKey: getGetMarketingFacebookPostsQueryKey() });
  };
}

export function useFacebookConnection() {
  return useGetMarketingFacebook({ query: { staleTime: 10_000 } });
}

export function useFacebookPosts(limit = 100) {
  return useGetMarketingFacebookPosts(
    { limit },
    { query: { staleTime: 5_000, refetchInterval: 15_000 } },
  );
}

export function useSaveFacebookConnection() {
  const invalidate = useInvalidateMarketing();

  return usePutMarketingFacebook({ mutation: { onSuccess: invalidate } });
}

export function useTestFacebookConnection() {
  const invalidate = useInvalidateMarketing();

  return usePostMarketingFacebookTest({ mutation: { onSuccess: invalidate } });
}

export function useDisconnectFacebook() {
  const invalidate = useInvalidateMarketing();

  return useDeleteMarketingFacebook({ mutation: { onSuccess: invalidate } });
}

export function useCreateFacebookPost() {
  const invalidate = useInvalidateMarketing();

  return usePostMarketingFacebookPosts({ mutation: { onSuccess: invalidate } });
}

export function useUpdateFacebookPost() {
  const invalidate = useInvalidateMarketing();

  return usePatchMarketingFacebookPostsId({ mutation: { onSuccess: invalidate } });
}

export function useDeleteFacebookPost() {
  const invalidate = useInvalidateMarketing();

  return useDeleteMarketingFacebookPostsId({ mutation: { onSuccess: invalidate } });
}

export function usePublishFacebookPostNow() {
  const invalidate = useInvalidateMarketing();

  return usePostMarketingFacebookPostsIdPostNow({ mutation: { onSuccess: invalidate } });
}
