package vyzorix

// MetricStatsDTO.
#MetricStatsDTO: {
        current: float64
        avg: float64
        min: float64
        max: float64
}

// MessageResult.
#MessageResult: {
        message: string
}

// MemberActionRequest carries the explanation for a membership change. The reason is
// shown to the affected member, so a suspension or removal is explainable rather than
// mysterious.
#MemberActionRequest: {
        reason?: string
}

// MeResult.
#MeResult: {
        selected_organization?: #OrganizationInfo
        // Set when the user's last organisation requires MFA and the account has
        // not enrolled: the session is left without an organisation, so the
        // client can still route the user to enrolment after a page reload.
        mfa_policy_blocked_org?: string
        id: string
        email: string
        name: string
        avatar_url?: string
        last_organization_id?: string
        organizations: [...#OrganizationInfo]
        mfa_enabled: bool
        mfa_enrollment_required: bool
        email_verified: bool
        needs_organization: bool
        // When the account was created (Unix millis) — the profile's "joined".
        created_at: int64
        // The most recent login (Unix millis). 0 when none recorded.
        last_login_at: int64
}

// ProfileActionResult — the outcome of a profile mutation (name/avatar).
#ProfileActionResult: {
        id: string
        name: string
        avatar_url?: string
        email: string
}

// ProfileSummaryResult — the counts shown on the profile page.
#ProfileSummaryResult: {
        active_sessions: int
        actions: int
}

// TimelineEventResult — matches the runtime diagnostics EventDTO wire shape.
#TimelineEventResult: {
        data?: {[string]: _}
        id: string
        type: string
        timestamp: int64
}

// TimelineResult — matches the runtime diagnostics TimelineResponse wire shape
// ({ events, pagination }), NOT the previous { nextCursor, events, hasMore }.
#TimelineResult: {
        events: [...#TimelineEventResult]
        pagination: #CursorPaginationResult
}

// MetricAggregateResult.
#MetricAggregateResult: {
        avg: float64
        min: float64
        max: float64
}

// DeviceSurfaceAccess — the levels the caller holds on one device surface (a
// console tab). The client renders tabs and controls from these flags; it never
// derives authority from a role name.
#DeviceSurfaceAccess: {
        key: string
        read: bool
        write: bool
        delete: bool
}

// CapabilitiesResult — the caller's effective permissions across the three
// grant stores. Each entry is the wire form "action:scope"; the three lists are
// kept separate because they come from different stores and a client shows them
// in different contexts. device_surfaces is the same authority rendered per
// device tab, so the console does not have to know the action names.
#CapabilitiesResult: {
        personal: [...string]
        instance: [...string]
        org: [...string]
        instance_role: string
        org_role: string
        device_surfaces: [...#DeviceSurfaceAccess]

        // The two state flags the console gates its navigation on, so the decision
        // comes from the server rather than from a client-side guess. A person with
        // no organisation sees only their account; an organisation with no device
        // has no device surface to show yet.
        has_organization: bool
        has_devices: bool
}
