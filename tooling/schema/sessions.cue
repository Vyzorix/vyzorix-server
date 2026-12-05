package vyzorix

// SessionInfo is one active session as the security tab lists it.
#SessionInfo: {
        id: string
        ip_address: string
        user_agent: string
        created_at: int64
        expires_at: int64
        selected_organization_id?: string
        user_id?: string
        is_current: bool
        // Last authenticated request that touched the session. Falls back to
        // created_at for sessions minted before activity tracking existed.
        last_activity_at: int64
        // When the second factor was last proved for this session. 0 when the
        // session never needed or has not yet completed MFA.
        mfa_verified_at: int64
        // Absolute idle deadline for this session's effective policy. 0 when the
        // policy sets no idle limit.
        idle_expires_at: int64
        // Effective idle timeout in minutes; 0 means no idle limit.
        idle_timeout_minutes: int
}

// SessionListResult.
#SessionListResult: {
        sessions: [...#SessionInfo]
        total: int
}

// ConcurrentSessionsResult.
#ConcurrentSessionsResult: {
        sessions: [...#SessionInfo]
        count: int
        has_concurrent: bool
}

// CurrentSessionResult is the current session's policy state. It is a separate
// shape from #SessionInfo because it carries the idle policy the client needs to
// warn before expiry, not just the timestamps.
#CurrentSessionResult: {
        id: string
        user_id: string
        ip_address: string
        user_agent: string
        selected_organization_id?: string
        created_at: int64
        last_activity_at: int64
        expires_at: int64
        idle_timeout_minutes: int
        idle_expires_at: int64
        mfa_verified_at: int64
        is_current: bool
}
