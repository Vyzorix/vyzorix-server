package vyzorix

// DeviceStatus.
#DeviceStatus: {
        device_id: string
        app_version: string
        device_class: string
        last_seen: int64
        online: bool
}

// DeviceListItem.
#DeviceListItem: {
        registered_at?: int64
        id: string
        imei?: string
        device_name?: string
        model?: string
        manufacturer?: string
        app_version?: string
        status: string
        last_seen?: int64
        online?: bool
        tags?: [...string]
}

// DeviceListResult.
#DeviceListResult: {
        nextCursor?: int
        devices: [...#DeviceListItem]
        total: int64
}

// DeviceDetailResult.
#DeviceDetailResult: {
        registered_at?: int64
        id: string
        imei?: string
        device_name?: string
        model?: string
        manufacturer?: string
        app_version?: string
        os_version?: string
        api_level?: int
        build_id?: string
        security_patch?: string
        supported_abis?: string
        ram_bytes?: int64
        storage_bytes?: int64
        status: string
        owner_id?: string
        owner_name?: string
        owner_email?: string
        is_owner?: bool
        personal?: bool
        last_seen?: int64
        tags?: [...string]
}

// DeviceCountResult.
#DeviceCountResult: {
        count: int
        serverTime?: int64
}

// DeviceTagsResult.
#DeviceTagsResult: {
        tags: [...string]
}

// SetDeviceTagsRequest.
#SetDeviceTagsRequest: {
        tags: [...string]
}

// DeviceSettingsResult.
#DeviceSettingsResult: {
        id: string
        deviceImei: string
        customName?: string
        location?: string
        metadata?: {[string]: string}
        thresholds?: #UserThresholds
        enforceHmac?: bool
        createdAt: string
        updatedAt: string
}

// UpdateDeviceSettingsRequest.
#UpdateDeviceSettingsRequest: {
        customName?: string
        location?: string
        metadata?: {[string]: string}
        thresholds?: #UserThresholds
        enforceHmac?: bool
}

// DeviceTagAddedResult.
#DeviceTagAddedResult: {
        added: string
}

// DeviceACLEntry is one member a device is shared with.
#DeviceACLEntry: {
        user_id: string
        created_by?: string
        created_at: int64
}

// DeviceACLResult is the share list for a device.
#DeviceACLResult: {
        entries: [...#DeviceACLEntry]
}

// GrantDeviceACLRequest names the member to share a device with.
#GrantDeviceACLRequest: {
        user_id: string
}

// DeviceTagRemovedResult.
#DeviceTagRemovedResult: {
        removed: string
}

// DeviceTransferRequest.
#DeviceTransferRequest: {
        target_organization_id: string
}

// DeviceTransferResult.
#DeviceTransferResult: {
        message?: string
        device_id?: string
        from_org_id?: string
        to_org_id?: string
        success: bool
        device_imei?: string
        source_org?: string
        target_org?: string
}

// DeviceFCMTokenRequest.
#DeviceFCMTokenRequest: {
        fcmToken: string
}

// DeviceDisconnectResult.
#DeviceDisconnectResult: {
        deviceId: string
        userId?: string
        disconnected: bool
}

// DeviceEvent.
#DeviceEvent: {
        created_at: int64
        data: {[string]: _}
        id: string
        device_id: string
        type: string
        severity?: string
        source?: string
        timestamp: int64
}

// DeviceEventListResult.
#DeviceEventListResult: {
        events: [...#DeviceEvent]
        has_more?: bool
        count?: int
}

// DeviceLog.
#DeviceLog: {
        timestamp: int64
        level: string
        message: string
        source?: string
}

// DeviceLogListResult.
#DeviceLogListResult: {
        logs: [...#DeviceLog]
        pagination: #Pagination
}

// UpdateDeviceStatusInfo.
#UpdateDeviceStatusInfo: {
        currentVersion?: string
        needsUpdate: bool
}

// UpdatePushDeviceCounts.
#UpdatePushDeviceCounts: {
        total: int
        pending: int
        sent: int
        acknowledged: int
        failed: int
}

// UpdateFailedDevice.
#UpdateFailedDevice: {
        deviceId: string
        reason: string
}

// UpdatePushHistoryDeviceCounts.
#UpdatePushHistoryDeviceCounts: {
        pending?: int
        sent?: int
        acknowledged?: int
        failed?: int
}

// UpdatePushDetailDevice.
#UpdatePushDetailDevice: {
        id: string
        deviceId: string
        deviceName?: string
        status: string
        sentAt?: int64
        acknowledgedAt?: int64
        error?: string
}

// DeviceUpdateStatusRequest.
#DeviceUpdateStatusRequest: {
        dispatchId: string
        deviceId: string
        status: string
        error?: string
}

// DeviceUpdateStatusResponse.
#DeviceUpdateStatusResponse: {
        message: string
        acknowledged: bool
}

// DeviceInspection.
#DeviceInspection: {
        battery?: float64
        device_id: string
        app_version: string
        last_seen: int64
        online: bool
        fcm_token_valid: bool
}

// DeviceInspectionResult.
#DevicePerformanceInfo: {
        cpuPercent?: float64
        cpuCores?: int
        load1?: float64
        load5?: float64
        load15?: float64
        memoryPercent?: float64
        memoryUsedBytes?: int64
        memoryTotalBytes?: int64
        appHeapPercent?: float64
        nativeHeapUsedBytes?: int64
        gpuPercent?: float64
        gpuAvailable?: bool
        batteryLevel?: int
        batteryCharging?: bool
        batteryTempC?: float64
        batteryHealth?: string
        networkConnected?: bool
        networkTransports?: string
        networkRxBps?: int64
        networkTxBps?: int64
        networkUtilizationPercent?: float64
        containerRxBps?: int64
        containerTxBps?: int64
        containerRxErrors?: int64
        containerTxErrors?: int64
        containerRxDropped?: int64
        containerTxDropped?: int64
        riskScore?: int
        riskTier?: string
	thermalStatus?: int
	thermalHeadroom?: float64
	storageDataFreeBytes?: int64
	storageDataTotalBytes?: int64
	storageEmulatedFreeBytes?: int64
	storageEmulatedTotalBytes?: int64
	powerSaveMode?: bool
	deviceIdleMode?: bool
	interactive?: bool
	displayWidthPx?: int
	displayHeightPx?: int
	displayDensityDpi?: int
	displayRefreshRateHz?: float64
	lowRamDevice?: bool
	deviceLocked?: bool
	rootDetected?: bool
	selinuxEnforcing?: bool
	emulator?: bool
	batteryPlugged?: string
	batteryTechnology?: string
	batteryChargeCounterUah?: int
	batteryEnergyCounterNwh?: int
	memoryCachedBytes?: int64
	memoryBuffersBytes?: int64
	memorySlabBytes?: int64
	memoryDirtyBytes?: int64
	memoryWritebackBytes?: int64
	gcCount?: int64
	gcTimeMs?: int64
	pssBytes?: int64
	rssBytes?: int64
	threadCount?: int
	processReadBytes?: int64
	processWriteBytes?: int64
	networkMetered?: bool
	wifiRssiDbm?: int
	wifiFrequencyMhz?: int
	appStorageAvailable?: bool
	uidNetworkAvailable?: bool
	uidNetworkRxBytes?: int64
	uidNetworkTxBytes?: int64
	installedAppsAvailable?: bool
	installedAppCount?: int
	wifiIdentityAvailable?: bool
	wifiSsid?: string
	wifiBssid?: string
	ipAddresses?: string
	dnsServers?: string
	cpuCorePercent?: [...float64]
	cpuFreqKHz?: [...int64]
	thermalZones?: [...#DeviceThermalZone]
	networkInterfaces?: [...#DeviceNetworkInterface]
	appStorage?: [...#DeviceAppStorage]
	installedApps?: [...string]
	cpuAvailable: bool
	loadAvailable: bool
	containerNetworkAvailable: bool
	selinuxAvailable: bool
	latitude?: float64
	longitude?: float64
	locationAccuracyM?: float64
	locationProvider?: string
	locationAt?: int64
	locationAvailable?: bool
	locationCountry?: string
	locationArea?: string
}

#DeviceRecommendation: {
        code: string
        severity: string
        title: string
        detail: string
        actions: [...string]
}

#DeviceInspectionResult: {
        connection: #DiagnosticsConnectionInfo
        identity: #DiagnosticsIdentityInfo
        software: #DiagnosticsSoftwareInfo
        registration: #DiagnosticsRegistrationInfo
        telemetry: #DiagnosticsTelemetryInfo
        performance?: #DevicePerformanceInfo
        recommendations: [...#DeviceRecommendation]
}

// DeviceLogEvent.
#DeviceLogEvent: {
        data?: {[string]: _}
        id: string
        type: string
        timestamp: int64
}

// DeviceLogEventListResult.
#DeviceLogEventListResult: {
        events: [...#DeviceLogEvent]
        pagination: #CursorPaginationResult
}

#DeviceThermalZone: {
	name: string
	tempC: float64
}

#DeviceNetworkInterface: {
	name: string
	rxBytes: int64
	txBytes: int64
	rxErrors: int64
	txErrors: int64
	rxDropped: int64
	txDropped: int64
}

#DeviceAppStorage: {
	packageName: string
	dataBytes: int64
	cacheBytes: int64
	codeBytes: int64
}

// DeregisteredDevice — a device retained after deregistration.
#DeregisteredDevice: {
id: string
imei: string
device_name: string
model: string
manufacturer: string
device_class: string
organization_id: string
deregistered_at: int64
deletion_scheduled_at: int64
last_seen: int64
}

// DeregisteredDeviceListResult.
#DeregisteredDeviceListResult: {
devices: [...#DeregisteredDevice]
}

// DeviceOverviewResult — one-call paint for the device overview. Sections the
// caller cannot read are omitted (nil) rather than denied.
#DeviceOverviewResult: {
        device: #DeviceDetailResult
        status?: #DeviceStatus
        connection?: #ConnectionStatusResult
        tags?: [...string]
        telemetry?: #TelemetryHistoryEntry
        metrics?: #TelemetryStatsResult
        pending_commands: int
        active_alerts: int
        recent_events?: [...#DeviceEvent]
}
