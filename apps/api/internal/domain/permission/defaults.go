package permission

// DefaultScopesForRole returns the scoped permissions a role grants by default.
// Mapping is by role name so this package stays dependency-free; the caller
// passes membership.Role (or another role string). Custom grants are added on
// top of these defaults by the user's permission evaluator.
func DefaultScopesForRole(roleName string) ScopedPermissions {
	// Guest is a contractor-style membership: the safe read surface for the devices
	// they own, without the member directory, the audit trail, service accounts or
	// provisioning. Device-level ownership is enforced by the handlers, because a
	// scope cannot express "only my own".
	guest := grantsOf(
		ActionDevicesRead,
		ActionDevicesTelemetryRead,
		ActionDevicesNotificationsRead,
		ActionAlertsRead,
		ActionUpdatesRead,
		ActionAssetsRead,
		ActionSettingsRead,
	)

	// Viewer is read-only and deliberately excludes the critical and
	// privacy-specific resources: shell, USB, device settings, logs, telemetry,
	// diagnostics, notifications, hosted apps, provisioning, members, service
	// accounts and audit. What remains is the safe read surface.
	viewer := grantsOf(
		ActionDevicesRead,
		ActionAlertsRead,
		ActionAnnotationsRead,
		ActionChatRead,
		ActionUpdatesRead,
		ActionAssetsRead,
		ActionSettingsRead,
	)

	// Operator is read-only across every org resource. It can see every tab and
	// read every payload, but holds no write or delete level anywhere.
	operator := grantsOf(
		ActionDevicesRead,
		ActionDevicesAssignmentRead,
		ActionDevicesCommandsRead,
		ActionDevicesShellRead,
		ActionDevicesUSBRead,
		ActionDevicesTelemetryRead,
		ActionDevicesDiagnosticsRead,
		ActionDevicesLogsRead,
		ActionDevicesNotificationsRead,
		ActionDevicesSettingsRead,
		ActionHostedAppsRead,
		ActionDevicesLauncherRead,
		ActionAlertsRead,
		ActionServiceAccountsRead,
		ActionAnnotationsRead,
		ActionChatRead,
		ActionProvisioningRead,
		ActionUpdatesRead,
		ActionAssetsRead,
		ActionMembersRead,
		ActionAuditRead,
		ActionSettingsRead,
	)

	// Admin is read+write across every resource. Delete is the org owner's
	// authority; audit and hosted apps have no write level, so they stay
	// read-only for admin.
	admin := grantsOf(
		ActionDevicesRead, ActionDevicesWrite,
		ActionDevicesAssignmentRead, ActionDevicesAssignmentWrite,
		ActionDevicesCommandsRead, ActionDevicesCommandsWrite,
		ActionDevicesShellRead, ActionDevicesShellWrite,
		ActionDevicesUSBRead, ActionDevicesUSBWrite,
		ActionDevicesTelemetryRead, ActionDevicesTelemetryWrite,
		ActionDevicesDiagnosticsRead, ActionDevicesDiagnosticsWrite,
		ActionDevicesLogsRead, ActionDevicesLogsWrite,
		ActionDevicesNotificationsRead, ActionDevicesNotificationsWrite,
		ActionDevicesSettingsRead, ActionDevicesSettingsWrite,
		ActionHostedAppsRead, ActionHostedAppsWrite,
		ActionDevicesLauncherRead, ActionDevicesLauncherWrite,
		ActionAlertsRead, ActionAlertsWrite,
		ActionServiceAccountsRead, ActionServiceAccountsWrite,
		ActionAnnotationsRead, ActionAnnotationsWrite,
		ActionChatRead, ActionChatWrite,
		ActionProvisioningRead, ActionProvisioningWrite,
		ActionUpdatesRead, ActionUpdatesWrite,
		ActionAssetsRead, ActionAssetsWrite,
		ActionMembersRead, ActionMembersWrite,
		ActionAuditRead,
		ActionSettingsRead, ActionSettingsWrite,
	)

	// super_admin is the only role with delete. It is admin plus every delete
	// level in the catalog.
	deletes := grantsOf(
		ActionDevicesDelete,
		ActionDevicesAssignmentDelete,
		ActionDevicesCommandsDelete,
		ActionDevicesShellDelete,
		ActionDevicesUSBDelete,
		ActionDevicesTelemetryDelete,
		ActionDevicesDiagnosticsDelete,
		ActionDevicesLogsDelete,
		ActionDevicesNotificationsDelete,
		ActionDevicesSettingsDelete,
		ActionAlertsDelete,
		ActionServiceAccountsDelete,
		ActionAnnotationsDelete,
		ActionChatDelete,
		ActionProvisioningDelete,
		ActionUpdatesDelete,
		ActionMembersDelete,
		ActionSettingsDelete,
	)

	// Publishing to a public Page is outward-facing, so marketing is not part of
	// any default org role. Only the instance owner holds it; every other member
	// can receive it through a time-boxed elevation granted by a super admin.
	superOnly := grantsOf(ActionMarketingRead, ActionMarketingWrite, ActionMarketingDelete)

	switch roleName {
	case "guest":
		return guest
	case "viewer":
		return viewer
	case "operator":
		return operator
	case "admin":
		return admin
	case "super_admin":
		return append(append(copyPermissions(admin), deletes...), superOnly...)
	default:
		// Unknown role: fall back to viewer-only (fail to the least privilege).
		return viewer
	}
}

// grantsOf builds a permission set at each action's own wildcard scope. The
// scope comes from the resource table, so a grant can never be attached to the
// wrong resource prefix.
func grantsOf(actions ...Action) ScopedPermissions {
	out := make(ScopedPermissions, 0, len(actions))
	for _, action := range actions {
		out = append(out, ScopedPermission{
			Action: action,
			Scope:  WildcardScope(RequiredScope(action)),
		})
	}
	return out
}

func copyPermissions(in ScopedPermissions) ScopedPermissions {
	out := make(ScopedPermissions, len(in))
	copy(out, in)
	return out
}

// DefaultTagsForRole returns the capability tags a role holds by default. It is
// the tag-axis counterpart of DefaultScopesForRole: the scoped permissions answer
// "on which resource may this role act", the tags answer "does this role hold the
// capability an API requires". Both are consulted; neither implies the other.
//
// The role ladder is the same four roles, each a strict superset of the one
// below, so a viewer can never satisfy a requirement a user cannot.
//
// Fail-closed: an unknown role falls back to the viewer set, mirroring
// DefaultScopesForRole.
func DefaultTagsForRole(roleName string) TagSet {
	viewer := TagSet{
		DataPublic,
		OpRead,
		ProtectionNormal,
		VisibilityPublic,
	}

	user := append(append(TagSet{}, viewer...),
		DataApp,
		DataPrivate,
		VisibilityPrivate,
	)

	admin := append(append(TagSet{}, user...),
		OpWrite,
		ProtectionDangerous,
		ProtectionSignature,
		DataHardware,
		HwUsb,
		HwBluetooth,
	)

	// super_admin holds the same tags as admin. That is not an oversight: the tag
	// axis carries capability dimensions (data, op, protection, visibility,
	// hardware), and super_admin's extra authority is org-admin *actions*
	// (admin.lockout, admin.impersonate), which the scoped engine grants and this
	// axis does not model.

	switch roleName {
	case "viewer":
		return viewer
	case "operator":
		return user
	case "admin":
		return admin
	case "super_admin":
		return admin
	default:
		return viewer
	}
}
