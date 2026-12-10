package permission

// DeviceSurface is one user-facing device screen. The key is the stable tab
// identifier the console renders; the actions are the catalog entries that
// gate that screen. Keeping the mapping here means the server and the client
// cannot disagree about which resource controls a tab.
type DeviceSurface struct {
	Key    string
	Read   Action
	Write  Action
	Delete Action
}

// DeviceSurfaceAccess is the resolved read/write/delete access for one
// surface. It is what /me/capabilities returns, so the console renders tabs and
// controls from the server's answer instead of deriving authority itself.
type DeviceSurfaceAccess struct {
	Key    string `json:"key"`
	Read   bool   `json:"read"`
	Write  bool   `json:"write"`
	Delete bool   `json:"delete"`
}

// deviceSurfaceCatalog is the single mapping from a device tab to the resource
// levels that gate it. Metrics and telemetry are two views of the same
// telemetry resource; apps has read and write because the console can control it.
var deviceSurfaceCatalog = []DeviceSurface{
	{Key: "overview", Read: ActionDevicesRead},
	{Key: "commands", Read: ActionDevicesCommandsRead, Write: ActionDevicesCommandsWrite, Delete: ActionDevicesCommandsDelete},
	{Key: "logs", Read: ActionDevicesLogsRead, Write: ActionDevicesLogsWrite, Delete: ActionDevicesLogsDelete},
	{Key: "metrics", Read: ActionDevicesTelemetryRead, Write: ActionDevicesTelemetryWrite, Delete: ActionDevicesTelemetryDelete},
	{Key: "telemetry", Read: ActionDevicesTelemetryRead, Write: ActionDevicesTelemetryWrite, Delete: ActionDevicesTelemetryDelete},
	{Key: "diagnostics", Read: ActionDevicesDiagnosticsRead, Write: ActionDevicesDiagnosticsWrite, Delete: ActionDevicesDiagnosticsDelete},
	{Key: "apps", Read: ActionHostedAppsRead, Write: ActionHostedAppsWrite},
	{Key: "launcher", Read: ActionDevicesLauncherRead, Write: ActionDevicesLauncherWrite},
	{Key: "settings", Read: ActionDevicesSettingsRead, Write: ActionDevicesSettingsWrite, Delete: ActionDevicesDelete},
	{Key: "terminal", Read: ActionDevicesShellRead, Write: ActionDevicesShellWrite, Delete: ActionDevicesShellDelete},
}

// DeviceSurfaces returns the catalog in declaration order.
func DeviceSurfaces() []DeviceSurface {
	out := make([]DeviceSurface, len(deviceSurfaceCatalog))
	copy(out, deviceSurfaceCatalog)
	return out
}

// DeviceSurfaceByKey resolves one surface by its tab key.
func DeviceSurfaceByKey(key string) (DeviceSurface, bool) {
	for _, surface := range deviceSurfaceCatalog {
		if surface.Key == key {
			return surface, true
		}
	}
	return DeviceSurface{}, false
}

// DeviceSurfaceAccesses resolves every surface against a permission set. A
// level is granted when the set holds that action at the resource's wildcard
// scope, which is the same check the route guards use.
func DeviceSurfaceAccesses(perms ScopedPermissions) map[string]DeviceSurfaceAccess {
	out := make(map[string]DeviceSurfaceAccess, len(deviceSurfaceCatalog))
	for _, surface := range deviceSurfaceCatalog {
		out[surface.Key] = DeviceSurfaceAccess{
			Key:    surface.Key,
			Read:   grantsAtWildcard(perms, surface.Read),
			Write:  grantsAtWildcard(perms, surface.Write),
			Delete: grantsAtWildcard(perms, surface.Delete),
		}
	}
	return out
}

// DeviceSurfaceAccessList renders the same access in catalog order for the
// wire. A list keeps the tab order stable and is what the OpenAPI contract
// carries; the client builds its lookup from it.
func DeviceSurfaceAccessList(perms ScopedPermissions) []DeviceSurfaceAccess {
	out := make([]DeviceSurfaceAccess, 0, len(deviceSurfaceCatalog))
	for _, surface := range deviceSurfaceCatalog {
		out = append(out, DeviceSurfaceAccess{
			Key:    surface.Key,
			Read:   grantsAtWildcard(perms, surface.Read),
			Write:  grantsAtWildcard(perms, surface.Write),
			Delete: grantsAtWildcard(perms, surface.Delete),
		})
	}
	return out
}

func grantsAtWildcard(perms ScopedPermissions, action Action) bool {
	if action == "" {
		return false
	}
	scope := RequiredScope(action)
	if scope == "" {
		return false
	}
	return perms.Grants(action, WildcardScope(scope))
}
