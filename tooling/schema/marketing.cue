package vyzorix

// MarketingConnection is the org-scoped link between a Vyzorix organisation and
// a social page. Secrets are never returned; the has_* flags say they are set.
#MarketingConnection: {
        provider: string
        connected: bool
        app_id: string
        page_id: string
        page_name: string
        page_link: string
        status: string
        has_app_secret: bool
        has_token: bool
        last_checked_at: int64
        last_error: string
        connected_by: string
        connected_at: int64
        updated_at: int64
}

// MarketingConnectionRequest sets or updates the connection. Empty
// app_secret/access_token keep the stored value on update.
#MarketingConnectionRequest: {
        app_id: string
        app_secret?: string
        page_id: string
        access_token?: string
}

// MarketingConnectionTestResult is the live Graph API check.
#MarketingConnectionTestResult: {
        ok: bool
        page_id: string
        page_name: string
        checked_at: int64
        error: string
}

// MarketingPost is one queued or published post.
#MarketingPost: {
        id: string
        org_id: string
        body: string
        link_url: string
        image_url: string
        media_id: string
        status: string
        scheduled_at: int64
        attempts: int
        facebook_post_id: string
        permalink_url: string
        error: string
        created_by: string
        created_at: int64
        updated_at: int64
        posted_at: int64
}

// MarketingPostRequest creates a post. scheduled_at is epoch milliseconds; 0
// keeps it as a draft.
#MarketingPostRequest: {
        body: string
        link_url?: string
        image_url?: string
        media_id?: string
        scheduled_at?: int64
}

// MarketingPostUpdateRequest edits a post that has not been published. Every
// field is a pointer so "absent" and "clear" are different requests.
#MarketingPostUpdateRequest: {
        body?: *string
        link_url?: *string
        image_url?: *string
        media_id?: *string
        scheduled_at?: int64
}

// MarketingMediaResult is an uploaded, unpublished Page photo.
#MarketingMediaResult: {
        media_id: string
}

// MarketingOverview is the Page's public counters and pictures.
#MarketingOverview: {
        page_id: string
        name: string
        link: string
        about: string
        profile_picture_url: string
        cover_picture_url: string
        followers_count: int
        likes_count: int
        post_count: int
}

// MarketingFeedPost is one Page post, including posts created outside Vyzorix.
#MarketingFeedPost: {
        id: string
        message: string
        permalink_url: string
        picture: string
        photos: [...string]
        created_time: int64
        shares: int
        likes: int
        comments: int
        my_reaction: string
}

// MarketingFeedResult is one page of the feed.
#MarketingFeedResult: {
        posts: [...#MarketingFeedPost]
        next_cursor: string
}

// MarketingStory is one active Page story.
#MarketingStory: {
        id: string
        media_type: string
        media_url: string
        permalink_url: string
        caption: string
        created_time: int64
        expires_time: int64
}

// MarketingStoryListResult is the active stories.
#MarketingStoryListResult: {
        stories: [...#MarketingStory]
}

// MarketingStoryRequest publishes an uploaded photo as a story.
#MarketingStoryRequest: {
        media_id: string
        caption?: string
}

// MarketingStoryResult is the created story.
#MarketingStoryResult: {
        id: string
        permalink_url: string
}

// MarketingComment is one comment on a post.
#MarketingComment: {
        id: string
        post_id: string
        message: string
        author: string
        permalink_url: string
        created_time: int64
        like_count: int
}

// MarketingCommentListResult.
#MarketingCommentListResult: {
        comments: [...#MarketingComment]
}

// MarketingCommentRequest posts a comment as the Page.
#MarketingCommentRequest: {
        message: string
}

// MarketingReactionRequest adds a reaction as the Page.
#MarketingReactionRequest: {
        type: string
}

// MarketingShareRequest shares a post to the Page's feed.
#MarketingShareRequest: {
        message?: string
}

// MarketingShareResult is the post created by a share.
#MarketingShareResult: {
        post_id: string
        permalink_url: string
}

// MarketingExternalPostUpdateRequest edits a post created outside Vyzorix.
#MarketingExternalPostUpdateRequest: {
        message: string
}

// MarketingPostListResult.
#MarketingPostListResult: {
        posts: [...#MarketingPost]
}

// MarketingDeletedResult.
#MarketingDeletedResult: {
        deleted: bool
}
