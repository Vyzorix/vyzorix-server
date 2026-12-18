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
        handle?: string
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

// PrivacyStatus is a member's declared presence label.
#PrivacyStatus: {
        text: string
        emoji: string
        until: int64
}

// PrivacyStatusPatch carries only the status fields a caller changes.
#PrivacyStatusPatch: {
        text?: *string
        emoji?: *string
        until?: *int64
}

// PrivacyDND is a member's recurring do-not-disturb window.
#PrivacyDND: {
        enabled: bool
        start_minute: int
        end_minute: int
        days: [...int]
        timezone: string
        // channels narrows the window to some delivery channels. Empty means
        // every channel, which is the behaviour before per-channel quiet hours.
        channels: [...string]
}

// PrivacySettings is the member-controlled privacy vocabulary.
#PrivacySettings: {
        hide_ip: bool
        hide_last_seen: bool
        hide_active_status: bool
        hide_from_audit: bool
        hide_email: bool
        hide_avatar: bool
        hide_role: bool
        hide_joined_at: bool
        hide_location: bool
        // hide_terminal hides command history, terminal sessions and recordings
        // from other members. hide_apps hides the installed-app inventory, app
        // logs and per-app activity. Both are independent of the personal-device
        // flag, which hides the whole device.
        hide_terminal: bool
        hide_apps: bool
        invisible_until: int64
        status: #PrivacyStatus
        dnd: #PrivacyDND
        contact: #PrivacyContact
}

// PrivacyContact is the member's control over being contacted by another member.
#PrivacyContact: {
        dm_policy: string
        mention_policy: string
        allow_list: [...string]
        mute_mentions_outside_hours: bool
}

// PrivacyPolicy is the organisation policy that bounds member controls.
#PrivacyPolicy: {
        member_privacy_overrides: bool
        presence_visibility: string
        presence_allow_list: [...string]
        redact_member_ips: bool
        redact_member_emails: bool
        redact_member_locations: bool
        redact_member_terminal: bool
        redact_member_apps: bool
        honour_audit_hiding: bool
}

// PrivacyResult is the member privacy read model.
#PrivacyResult: {
        settings: #PrivacySettings
        policy: #PrivacyPolicy
        dnd_active: bool
        invisible: bool
}

// PrivacyDNDPatch carries only the do-not-disturb fields a caller changes.
#PrivacyDNDPatch: {
        enabled?: *bool
        start_minute?: *int
        end_minute?: *int
        days?: *[...int]
        timezone?: *string
        channels?: *[...string]
}

// PrivacyContactPatch carries only the contact fields a caller changes.
#PrivacyContactPatch: {
        dm_policy?: *string
        mention_policy?: *string
        allow_list?: *[...string]
        mute_mentions_outside_hours?: *bool
}

// PrivacySettingsPatch carries only the privacy fields a caller changes.
#PrivacySettingsPatch: {
        hide_ip?: *bool
        hide_last_seen?: *bool
        hide_active_status?: *bool
        hide_from_audit?: *bool
        hide_email?: *bool
        hide_avatar?: *bool
        hide_role?: *bool
        hide_joined_at?: *bool
        hide_location?: *bool
        hide_terminal?: *bool
        hide_apps?: *bool
        invisible_until?: *int64
        status?: *#PrivacyStatusPatch
        dnd?: *#PrivacyDNDPatch
        contact?: *#PrivacyContactPatch
}

// PrivacyUpdateRequest is a partial member privacy update.
#PrivacyUpdateRequest: {
        settings: #PrivacySettingsPatch
}

// PrivacyAccessEvent is one admin view or unmask recorded for a member.
#PrivacyAccessEvent: {
        id: string
        actor_user_id: string
        actor_email?: string
        action: string
        resource_type?: string
        resource_id?: string
        created_at: int64
}

// PrivacyAccessResult is the member's access-transparency log.
#PrivacyAccessResult: {
        events: [...#PrivacyAccessEvent]
}
