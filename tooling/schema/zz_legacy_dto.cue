package vyzorix

// Legacy DTOs that handlers already return. They were added directly to the
// generated Go package before CUE was the single source of truth; declaring
// them here makes `build_schemas.py` reproduce the whole contract again.

// MFAEnableRequest is the old enable body. The current enrollment flow uses
// #MFAVerifySetupRequest; the type is kept because the handler still compiles
// against it.
#MFAEnableRequest: {
        code: string
        token: string
}

// MFAEnableResult is the old enable response.
#MFAEnableResult: {
        success: bool
        backup_codes?: [...string]
}

// GrantElevationRequest is a time-boxed permission grant.
#GrantElevationRequest: {
        user_id: string
        action: string
        scope: string
        ttl_minutes: int
        reason?: string
        delegable?: bool
}

// Elevation is one time-boxed grant as stored.
#Elevation: {
        id: string
        org_id: string
        user_id: string
        action: string
        scope: string
        granted_by: string
        granted_at: int64
        expires_at: int64
        reason?: string
        revoked_at?: int64
        revoked_by?: string
        delegable?: bool
}

// ElevationListResult is the elevation list response.
#ElevationListResult: {
        elevations: [...#Elevation]
}

// PermissionActionInfo is one catalogued action and its scope.
#PermissionActionInfo: {
        action: string
        scope: string
        access: string
}

// PermissionActionSetInfo is an action set and the members/roles it covers.
#PermissionActionSetInfo: {
        action: string
        members: [...string]
        roles: [...string]
}

// PermissionGrantInfo is one action:scope pair.
#PermissionGrantInfo: {
        action: string
        scope: string
}

// PermissionRoleDefaults is the default grants for a role.
#PermissionRoleDefaults: {
        role: string
        grants: [...#PermissionGrantInfo]
}

// PermissionCatalogResult is the full permission catalog.
#PermissionCatalogResult: {
        roles: [...string]
        actions: [...#PermissionActionInfo]
        action_sets: [...#PermissionActionSetInfo]
        role_defaults: [...#PermissionRoleDefaults]
        audit_actions: [...string]
}

// AccessAuditEntry is one personal access/security log row.
#AccessAuditEntry: {
        id: string
        message?: string
        created_at: int64
        actor_id: string
        actor_email: string
        actor_type: string
        action: string
        resource_type: string
        resource_id: string
        result: string
        ip_address: string
        old_value?: string
        new_value?: string
        metadata?: {[string]: string}
}

// AccessAuditListResult is the paged access log.
#AccessAuditListResult: {
        entries: [...#AccessAuditEntry]
        total: int
        page: int
        limit: int
        total_pages: int
}

// GrantablePermission is a grant the caller may hand out.
#GrantablePermission: {
        action: string
        scope: string
        source: string
        expires_at?: int64
}

// GrantablePermissionListResult is the grantable-permission list.
#GrantablePermissionListResult: {
        permissions: [...#GrantablePermission]
}
