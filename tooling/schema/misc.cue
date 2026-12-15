package vyzorix

// ErrorResponse.
#ErrorResponse: {
        fields?: {[string]: string}
        error: string
        message: string
        trace_id?: string
        docs?: string
}

// Pagination.
#Pagination: {
        page: int
        limit: int
        total: int64
        total_pages: int
}

// DeletedResult.
#DeletedResult: {
        deleted: bool
}

// RevokedResult.
#RevokedResult: {
        revoked: bool
}

// AdminClient.
#AdminClient: {
        id: string
        last_request_at?: int64
        name: string
        user_id: string
        platform: string
        allowed_origins: [...string]
        allowed_paths: [...string]
        created_at: int64
        rate_limit: int
        request_count: int64
        updated_at: int64
        is_active: bool
}

// AdminClientListResult.
#AdminClientListResult: {
        clients: [...#AdminClient]
        total: int
}

// AdminClientResult.
#AdminClientResult: {
        client: #AdminClient
}

// SupportBundleResult.
#SupportBundleResult: {
        generated_at: string
        hostname: string
        go_version: string
        goroutines: int
        go_max_procs: int
        go_num_cpu: int
        schema_version?: int
        device_count?: int
        org_count?: int
        user_count?: int
}

// SystemInfoResult.
#SystemInfoResult: {
        generated_at: string
        version: string
        go_version: string
        hostname: string
        uptime_seconds: int64
        goroutines: int
        go_num_cpu: int
        database: string
        schema_version?: int
        device_count?: int
        org_count?: int
        user_count?: int
}

// InstanceShardMetrics is one shard's runtime counters.
#InstanceShardMetrics: {
    shard: int
    up: bool
    breaker: string
    queue_depth: int64
    submitted: int64
    persisted: int64
    dropped: int64
    errors: int64
    last_batch_rows: int
    flush_seconds: float
    write_seconds: float
}

// InstanceTelemetryMetrics is the ingest totals across shards.
#InstanceTelemetryMetrics: {
    submitted: int64
    persisted: int64
    dropped: int64
    queue_depth: int64
    write_errors: int64
}

// InstanceRollupMetrics is the rollup worker's last pass.
#InstanceRollupMetrics: {
    flush_seconds: float
    rows_total: int64
}

// InstanceRetentionMetrics is the retention worker's last sweep.
#InstanceRetentionMetrics: {
    seconds: float
    deleted: {[string]: int64}
}

// InstanceLimitMetrics is the VM-derived capacity the process runs with.
#InstanceLimitMetrics: {
    ws_connections: int
    ws_max_connections: int
    ws_goroutines: int
    ws_send_queue_depth: int
    pty_max_sessions: int
    auth_max_concurrent: int
    subscription_workers: int
    fd_limit: int64
    somaxconn: int
    memory_bytes: int64
    cpus: int
}

// InstanceMetricsResult is the instance admin's runtime metrics snapshot.
#InstanceMetricsResult: {
    generated_at: string
    limits: #InstanceLimitMetrics
    telemetry: #InstanceTelemetryMetrics
    rollup: #InstanceRollupMetrics
    retention: #InstanceRetentionMetrics
    shards: [...#InstanceShardMetrics]
}

// LogoutRequest.
#LogoutRequest: {
        all_devices: bool
}

// SuccessResult.
#SuccessResult: {
        message?: string
        success: bool
}

// LockoutStatusResult.
#LockoutStatusResult: {
        unlock_at?: int64
        reason?: string
        attempts: int
        max_attempts?: int
        locked: bool
        retry_after?: int64
}

// RevokeResult.
#RevokeResult: {
        message?: string
        revoked_count?: int
        success: bool
}

// PushNotifications.
#PushNotifications: {
        thresholdBreach: bool
        deviceOffline: bool
        deviceOnline: bool
        updateAvailable: bool
        commandFailed: bool
        registrationRequest: bool
}

// WebhookNotifications.
#WebhookNotifications: {
        url: string
        secret?: string
        types: [...string]
        enabled: bool
}

// SlackNotifications is the result of the Slack OAuth link-up. The bot token is
// never serialised to a client.
#SlackNotifications: {
        connected: bool
        teamId?: string
        teamName?: string
        slackUserId?: string
        channelId?: string
        channelName?: string
}

// NotificationSettings.
#NotificationSettings: {
        channels: [...string]
        webhook: #WebhookNotifications
        email: #EmailNotifications
        push: #PushNotifications
        slack: #SlackNotifications
        enabled: bool
        criticalOnly: bool
        digestEnabled: bool
        digestWindowMinutes: int
        emailAddress?: string
}

// SlackChannel is a channel the linked bot can post to.
#SlackChannel: {
        id: string
        name: string
}

// SlackChannelsResult.
#SlackChannelsResult: {
        channels: [...#SlackChannel]
}

// NotificationHistoryEntry is one delivered (or failed) notification.
#NotificationHistoryEntry: {
        id: string
        eventType: string
        channel: string
        deviceId?: string
        deviceName?: string
        errorMsg?: string
        payload?: string
        sentAt: int64
        success: bool
}

// NotificationHistoryResult.
#NotificationHistoryResult: {
        entries: [...#NotificationHistoryEntry]
        total: int
        unread: int
        limit: int
        offset: int
}

// MarkNotificationsReadResult.
#MarkNotificationsReadResult: {
        unread: int
}

// PushSubscriptionRequest is the browser's PushSubscription.toJSON().
#PushSubscriptionRequest: {
        endpoint: string
        keys: #PushSubscriptionKeys
}

// PushSubscriptionKeys.
#PushSubscriptionKeys: {
        p256dh: string
        auth: string
}

// PushPublicKeyResult carries the VAPID public key the browser needs to subscribe.
#PushPublicKeyResult: {
        publicKey: string
        enabled: bool
}

// PushTestResult reports how many browser subscriptions a test push reached.
#PushTestResult: {
        delivered: int
}

// ClientSettings.
#ClientSettings: {
        serverUrl: string
        deviceId: string
        requestTimeoutMs: int
        logBufferLimit: int
        signalHistoryLimit: int
        autoReconnect: bool
        strictHmac: bool
        notificationsEnabled: bool
}

// SettingsResponseResult.
#SettingsResponseResult: {
        notifications?: #NotificationSettings
        client?: #ClientSettings
        preferences?: {[string]: _}
}

// ThresholdsResult.
#ThresholdsResult: {
        thresholds?: #UserThresholds
}

// PreferenceValue is one resolved preference together with the tier that
// supplied it. Without the source a client cannot tell "the organisation set
// this" from "this is the system default".
#PreferenceValue: {
        value: _
        source: string
        // enforced is true when the organisation has made this key binding, so a
        // client can say "locked by your organisation" instead of offering an
        // override that will not take effect.
        enforced?: bool
}

// PreferencesResult.
#PreferencesResult: {
        preferences: {[string]: _}
        theme: string
        // The effective value of every inheritable preference (user > org >
        // system default), so a client applies the cascade without reading the
        // organisation's settings, which a non-admin cannot.
        resolved?: {[string]: string}
        // The same effective set with per-key provenance.
        sources?: {[string]: #PreferenceValue}
}

// OrganizationPreferencesResult is the organisation tier of the cascade: only
// the values the organisation has explicitly set, never system defaults, plus
// the keys it has made binding.
#OrganizationPreferencesResult: {
        preferences: {[string]: _}
        enforced: [...string]
}

// OrganizationPreferencesUpdateRequest is a flat map of option keys. A null or
// empty-string value clears the option so the next tier applies.
//
// enforcedKeys and unenforcedKeys change which options are binding without
// touching their values, so an administrator can lock a setting and still edit
// it later without the edit silently unlocking it.
#OrganizationPreferencesUpdateRequest: {
        preferences: {[string]: _}
        enforcedKeys?: [...string]
        unenforcedKeys?: [...string]
}

// OrganizationPolicyResult is the organisation's explicit policy values, plus
// the schema default and metadata for every known key so a console can render
// the full set without a second call.
#OrganizationPolicyResult: {
        policy: {[string]: _}
        defaults: {[string]: _}
}

// OrganizationPolicyUpdateRequest is a flat map of policy keys. A null value
// clears the key, returning it to its schema default.
#OrganizationPolicyUpdateRequest: {
        policy: {[string]: _}
}

// WebhookTestResult.
#WebhookTestResult: {
        error?: string
        message?: string
        statusCode?: int
        responseTime?: int64
        success: bool
}

// WebhookSecretResult.
#WebhookSecretResult: {
        secret: string
}

// DownloadProgressRequest.
#DownloadProgressRequest: {
        device_id: string
        version: string
        progress: int
}

// DownloadProgressResult.
#DownloadProgressResult: {
        recorded: bool
}

// WebhookTestRequest.
#WebhookTestRequest: {
        url: string
}

// CursorPaginationResult.
#CursorPaginationResult: {
        nextCursor?: string
        limit: int
        hasMore: bool
}
