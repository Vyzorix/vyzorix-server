import { useQueryClient } from '@tanstack/react-query';
import {
  getGetMarketingFacebookFeedPostIdCommentsQueryKey,
  getGetMarketingFacebookFeedQueryKey,
  getGetMarketingFacebookOverviewQueryKey,
  getGetMarketingFacebookStoriesQueryKey,
  getGetMarketingFacebookPostsQueryKey,
  getGetMarketingFacebookQueryKey,
  useDeleteMarketingFacebook,
  useDeleteMarketingFacebookCommentsCommentId,
  useDeleteMarketingFacebookFeedPostId,
  useDeleteMarketingFacebookFeedPostIdReactions,
  useDeleteMarketingFacebookPostsId,
  useGetMarketingFacebook,
  useGetMarketingFacebookFeed,
  useGetMarketingFacebookFeedPostIdComments,
  useGetMarketingFacebookOverview,
  useGetMarketingFacebookStories,
  useGetMarketingFacebookPosts,
  usePatchMarketingFacebookFeedPostId,
  usePatchMarketingFacebookPostsId,
  usePostMarketingFacebookCommentsCommentIdLike,
  usePostMarketingFacebookFeedPostIdComments,
  usePostMarketingFacebookFeedPostIdReactions,
  usePostMarketingFacebookFeedPostIdShare,
  usePostMarketingFacebookPosts,
  usePostMarketingFacebookMedia,
  usePostMarketingFacebookStories,
  usePostMarketingFacebookPostsIdPostNow,
  usePostMarketingFacebookTest,
  usePutMarketingFacebook,
} from '@/generated-rq/marketing/marketing-facebook';

export type {
  MarketingComment,
  MarketingConnection,
  MarketingConnectionRequest,
  MarketingConnectionTestResult,
  MarketingFeedPost,
  MarketingOverview,
  MarketingPost,
  MarketingPostRequest,
  MarketingStory,
  MarketingStoryRequest,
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

export function useFacebookOverview() {
  return useGetMarketingFacebookOverview({ query: { staleTime: 30_000 } });
}

export function useFacebookFeed(limit = 25) {
  return useGetMarketingFacebookFeed({ limit }, { query: { staleTime: 15_000 } });
}

export function useFacebookStories() {
  return useGetMarketingFacebookStories({ query: { staleTime: 15_000 } });
}

export function useCreateFacebookStory() {
  const queryClient = useQueryClient();

  return usePostMarketingFacebookStories({
    mutation: {
      onSuccess: () => {
        void queryClient.invalidateQueries({
          queryKey: getGetMarketingFacebookStoriesQueryKey(),
        });
      },
    },
  });
}

export function useFacebookComments(postId: string | undefined) {
  return useGetMarketingFacebookFeedPostIdComments(postId ?? '', undefined, {
    query: { enabled: Boolean(postId), staleTime: 10_000 },
  });
}

export function useCreateFacebookComment() {
  const queryClient = useQueryClient();

  return usePostMarketingFacebookFeedPostIdComments({
    mutation: {
      onSuccess: (_data, variables) => {
        void queryClient.invalidateQueries({
          queryKey: getGetMarketingFacebookFeedPostIdCommentsQueryKey(variables.postId),
        });
        void queryClient.invalidateQueries({ queryKey: getGetMarketingFacebookFeedQueryKey() });
      },
    },
  });
}

export function useDeleteFacebookComment(postId: string) {
  const queryClient = useQueryClient();

  return useDeleteMarketingFacebookCommentsCommentId({
    mutation: {
      onSuccess: () => {
        void queryClient.invalidateQueries({
          queryKey: getGetMarketingFacebookFeedPostIdCommentsQueryKey(postId),
        });
      },
    },
  });
}

export function useLikeFacebookComment(postId: string) {
  const queryClient = useQueryClient();

  return usePostMarketingFacebookCommentsCommentIdLike({
    mutation: {
      onSuccess: () => {
        void queryClient.invalidateQueries({
          queryKey: getGetMarketingFacebookFeedPostIdCommentsQueryKey(postId),
        });
      },
    },
  });
}

export function useReactFacebookPost() {
  const queryClient = useQueryClient();

  return usePostMarketingFacebookFeedPostIdReactions({
    mutation: {
      onSuccess: () => {
        void queryClient.invalidateQueries({ queryKey: getGetMarketingFacebookFeedQueryKey() });
      },
    },
  });
}

export function useUnreactFacebookPost() {
  const queryClient = useQueryClient();

  return useDeleteMarketingFacebookFeedPostIdReactions({
    mutation: {
      onSuccess: () => {
        void queryClient.invalidateQueries({ queryKey: getGetMarketingFacebookFeedQueryKey() });
      },
    },
  });
}

export function useShareFacebookPost() {
  const queryClient = useQueryClient();

  return usePostMarketingFacebookFeedPostIdShare({
    mutation: {
      onSuccess: () => {
        void queryClient.invalidateQueries({ queryKey: getGetMarketingFacebookFeedQueryKey() });
        void queryClient.invalidateQueries({ queryKey: getGetMarketingFacebookOverviewQueryKey() });
      },
    },
  });
}

export function useUpdateFacebookFeedPost() {
  const queryClient = useQueryClient();

  return usePatchMarketingFacebookFeedPostId({
    mutation: {
      onSuccess: () => {
        void queryClient.invalidateQueries({ queryKey: getGetMarketingFacebookFeedQueryKey() });
      },
    },
  });
}

export function useDeleteFacebookFeedPost() {
  const queryClient = useQueryClient();

  return useDeleteMarketingFacebookFeedPostId({
    mutation: {
      onSuccess: () => {
        void queryClient.invalidateQueries({ queryKey: getGetMarketingFacebookFeedQueryKey() });
        void queryClient.invalidateQueries({ queryKey: getGetMarketingFacebookOverviewQueryKey() });
      },
    },
  });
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

export function useUploadFacebookMedia() {
  return usePostMarketingFacebookMedia();
}

export function usePublishFacebookPostNow() {
  const invalidate = useInvalidateMarketing();

  return usePostMarketingFacebookPostsIdPostNow({ mutation: { onSuccess: invalidate } });
}
