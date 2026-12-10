package vyzorix

// CreateOrganizationRequest.
#CreateOrganizationRequest: {
        name: string
        description: string
        role: string
        maxMembers: int
}

// SelectOrganizationRequest.
#SelectOrganizationRequest: {
        organization_id: string
}

// Organization.
#Organization: {
        id: string
        name: string
        description?: string
        created_by: string
        created_at: int64
        updated_at?: int64
        max_members: int
        is_active: bool
        // lifecycle is the authoritative state: active, paused or archived.
        // is_active cannot tell paused from deleted, so a client that needs
        // the difference reads this.
        lifecycle: string
        member_count?: int
}

// OrganizationListResult.
#OrganizationListResult: {
        organizations: [...#Organization]
}

// SelectOrganizationResult.
#SelectOrganizationResult: {
        organization_id: string
        organization_name: string
        role: string
}

// OrganizationInfo.
#OrganizationInfo: {
        id: string
        name: string
        role: string
}

// OrganizationSettingsResult.
#OrganizationSettingsResult: {
        defaultThresholds?: #UserThresholds
        id: string
        organizationId: string
        timezone: string
        dateFormat: string
        createdAt: string
        updatedAt: string
        alertCooldownMinutes: int
        theme: string
        weekStart: string
}

// UpdateOrganizationSettingsRequest.
#UpdateOrganizationSettingsRequest: {
        timezone?: string
        dateFormat?: string
        alertCooldownMinutes?: int
        defaultThresholds?: #UserThresholds
        theme?: string
        weekStart?: string
}

// UpdateInstanceRoleRequest sets an account's instance role.
#UpdateInstanceRoleRequest: {
        role: string
}

// InstanceUser is one account as the instance-admin surface sees it.
#InstanceUser: {
        id: string
        email: string
        name: string
        instance_role: string
        disabled: bool
}

// InstanceUserListResult is the set of accounts holding instance authority.
#InstanceUserListResult: {
        users: [...#InstanceUser]
}

// GrantInstanceRoleRequest grants instance authority, optionally time-boxed.
// ttl_minutes > 0 makes the grant a just-in-time elevation that lapses on its own.
#GrantInstanceRoleRequest: {
        user_id: string
        role: string
        ttl_minutes?: int
        reason?: string
}

// OrganizationOIDCConfig is an organisation's SSO configuration without the
// client secret.
#OrganizationOIDCConfig: {
        configured: bool
        issuer: string
        client_id: string
        scopes: [...string]
        default_role: string
        allowed_email_domains: [...string]
        auto_provision: bool
        enabled: bool
        button_label: string
        has_client_secret: bool
        callback_url: string
        updated_at: int64
}

// SetOrganizationOIDCConfigRequest writes the configuration. An empty
// client_secret keeps the stored one.
#SetOrganizationOIDCConfigRequest: {
        issuer?: string
        client_id?: string
        client_secret?: string
        scopes?: [...string]
        default_role?: string
        allowed_email_domains?: [...string]
        auto_provision?: bool
        enabled?: bool
        button_label?: string
}

// OIDCStatus is the public SSO availability for the login page.
#OIDCStatus: {
        enabled: bool
        button_label: string
}

// OIDCDiscoveryResult is the provider's discovered endpoints.
#OIDCDiscoveryResult: {
        issuer: string
        authorization_endpoint: string
        token_endpoint: string
        jwks_uri: string
        userinfo_endpoint?: string
}

// UpdateOrganizationRequest.
#UpdateOrganizationRequest: {
        name?: string
        maxMembers?: int
        isActive?: bool
}
