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
        // impersonated_by is the administrator acting through a break-glass
        // session; the actor fields stay the subject.
        impersonated_by?: string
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

// ConsentRecord is one accepted legal document version for a member.
#ConsentRecord: {
        user_id: string
        kind: string
        version: string
        accepted_at: int64
        content_hash?: string
}

// ConsentRecordListResult lists the organisation's consent ledger.
#ConsentRecordListResult: {
        records: [...#ConsentRecord]
}

// DsarRequestInput asks for one member's data bundle.
#DsarRequestInput: {
        user_id: string
        reason?: string
}

// DsarRequestEntry is one data-subject access request.
#DsarRequestEntry: {
        id: string
        user_id: string
        reason?: string
        status: string
        requested_by: string
        processed_by?: string
        resolution?: string
        requested_at: int64
        processed_at?: int64
        due_at?: int64
}

// DsarRequestListResult lists data-subject access requests.
#DsarRequestListResult: {
        requests: [...#DsarRequestEntry]
}

// SelfDsarRequestInput is a member's own data-subject request.
#SelfDsarRequestInput: {
        reason?: string
}

// AccountErasureRequest confirms an irreversible account erasure.
#AccountErasureRequest: {
        confirm: string
}

// RejectDsarRequest is an administrator's decision not to fulfil.
#RejectDsarRequest: {
        resolution?: string
}

// DsarBundle is one member's data, assembled for a data-subject request.
#DsarBundle: {
        generated_at: int64
        profile: #ExportedProfile
        consents: [...#ConsentRecord]
        devices: [...#ExportedDevice]
        sessions: [...#ExportedSession]
        access_events: [...#PrivacyAccessEvent]
        erasure_requests: [...#ErasureRequestResult]
        audit_entries: [...#AccessAuditEntry]
}

// CompliancePosture is the deployment's public geo and residency posture, for the
// public site's compliance notice.
#CompliancePosture: {
        region: string
        restricted: bool
        allowed_countries: [...string]
        caller_country: string
        permitted: bool
}

// DeploymentRegionResult is the region this deployment declares.
#DeploymentRegionResult: {
        region: string
}

// AnomalyFinding is one rule hit from an anomaly scan.
#AnomalyFinding: {
        id?: string
        type: string
        severity: string
        actor_user_id?: string
        resource_id?: string
        detail: string
        count: int
        first_at: int64
        last_at: int64
        acknowledged_at?: int64
        acknowledged_by?: string
        acknowledged_note?: string
}

// AnomalyAcknowledgeRequest marks a finding as expected.
#AnomalyAcknowledgeRequest: {
        note?: string
}

// AnomalyScanResult lists the findings of one scan.
#AnomalyScanResult: {
        findings: [...#AnomalyFinding]
}

// SensitiveActionApprovalRequest asks a second administrator to approve one
// sensitive action on one device.
#SensitiveActionApprovalRequest: {
        action: string
        resource_id: string
        reason: string
}

// SensitiveActionApprovalEntry is one approval in the organisation's queue.
#SensitiveActionApprovalEntry: {
        id: string
        action: string
        resource_id?: string
        reason?: string
        status: string
        requested_by: string
        approved_by?: string
        created_at: int64
        expires_at: int64
        approved_at?: int64
        consumed_at?: int64
}

// TerminalApprovalStatus reports whether a terminal open needs an approval and
// which of the caller's approvals can be used for this device.
#TerminalApprovalStatus: {
        required: bool
        approvals: [...#SensitiveActionApprovalEntry]
}

// SensitiveActionApprovalListResult lists approvals.
#SensitiveActionApprovalListResult: {
        approvals: [...#SensitiveActionApprovalEntry]
}

// MemberContactRequest is a direct message from one member to another.
#MemberContactRequest: {
        message: string
        mention?: bool
}

// MemberHandle is one mention handle for @ autocomplete.
#MemberHandle: {
        handle: string
        user_id: string
        name: string
}

// MemberHandleListResult lists the handles a caller may mention.
#MemberHandleListResult: {
        handles: [...#MemberHandle]
}

// MemberContactResult reports whether the message was delivered or held, and
// which members it mentioned.
#MemberContactResult: {
        delivered: bool
        reason?: string
        mentioned: [...string]
}

// AuditChainResult is the outcome of verifying the audit tamper-evidence chain.
#AuditChainResult: {
        ok: bool
        checked: int
        broken_at?: string
        from_seq?: int64
        full: bool
}

// CreateAuditExportRequest carries the reason for a bulk export.
#CreateAuditExportRequest: {
        reason?: string
}

// AuditExportRequestResult is a pending export approval.
#AuditExportRequestResult: {
        id: string
        status: string
        expires_at: int64
}

// AuditExportRequestEntry is one export approval in the organisation's queue.
#AuditExportRequestEntry: {
        id: string
        status: string
        reason?: string
        requested_by: string
        approved_by?: string
        created_at: int64
        expires_at: int64
        consumed_at?: int64
}

// AuditExportRequestListResult lists export approvals.
#AuditExportRequestListResult: {
        requests: [...#AuditExportRequestEntry]
}

// ErasureRequestInput carries the member's reason for erasure.
#ErasureRequestInput: {
        reason?: string
}

// ErasureRequestResult is one erasure request. The member's own read and the
// administrator queue share the shape; user_id and reason are what the queue needs
// to act, and they are the member's own facts.
#ErasureRequestResult: {
        id: string
        status: string
        user_id?: string
        reason?: string
        requested_at: int64
        resolution?: string
        processed_by?: string
        processed_at?: int64
}

// ErasureRequestListResult lists erasure requests.
#ErasureRequestListResult: {
        requests: [...#ErasureRequestResult]
}

// ResolveErasureRequest is an administrator's decision.
#ResolveErasureRequest: {
        status: string
        resolution?: string
}

// ExportedProfile is the member's own account facts in a data export.
#ExportedProfile: {
        id: string
        email: string
        name: string
}

// ExportedDevice is one device the member owns.
#ExportedDevice: {
        id: string
        name?: string
        model?: string
        registered_at: int64
        personal: bool
}

// ExportedSession is one active session of the member.
#ExportedSession: {
        id: string
        created_at: int64
        ip_address?: string
        user_agent?: string
}

// PersonalDataExportResult is the member's self-service data export.
#PersonalDataExportResult: {
        generated_at: int64
        profile: #ExportedProfile
        privacy: #PrivacyResult
        devices: [...#ExportedDevice]
        sessions: [...#ExportedSession]
        access_events: [...#PrivacyAccessEvent]
        audit_entries: [...#AccessAuditEntry]
}
