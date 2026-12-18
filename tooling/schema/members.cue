package vyzorix

// OrganizationMember. The membership facts (role, status, joined) are
// per-organisation; avatar_url and last_seen are the account's, joined in so the
// members table can render an avatar and a last-seen column without a second
// request.
#OrganizationMember: {
        id: string
        organization_id: string
        user_id: string
        role: string
        status: string
        invited_by?: string
        joined_at?: int64
        removed_at?: int64
        suspended_at?: int64
        user_name?: string
        user_email?: string
        user_handle?: string
        avatar_url?: string
        last_seen?: int64
        active: bool
        mfa_enabled: bool
        // custom_status replaces the raw active dot when the member declared one.
        custom_status?: string
        custom_status_emoji?: string
        custom_status_until?: int64
        // guest marks a contractor-style membership with limited visibility.
        guest: bool
}

// OrganizationMemberListResult.
#OrganizationMemberListResult: {
        members: [...#OrganizationMember]
}

// UpdateMemberRoleRequest.
#UpdateMemberRoleRequest: {
        role: string
}

// MemberGuestRequest marks a membership as a guest or a regular member.
#MemberGuestRequest: {
        guest: bool
}
