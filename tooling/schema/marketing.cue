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
        scheduled_at?: int64
}

// MarketingPostUpdateRequest edits a post that has not been published. Every
// field is a pointer so "absent" and "clear" are different requests.
#MarketingPostUpdateRequest: {
        body?: *string
        link_url?: *string
        image_url?: *string
        scheduled_at?: int64
}

// MarketingPostListResult.
#MarketingPostListResult: {
        posts: [...#MarketingPost]
}

// MarketingDeletedResult.
#MarketingDeletedResult: {
        deleted: bool
}
