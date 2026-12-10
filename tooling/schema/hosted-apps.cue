package vyzorix

// Hosted apps. The console sees one device's apps; the device is the only
// source of live state, so the list and timeline are command-backed reads.

#HostedAppDesiredArtifact: {
        name: string
        sha256?: string
        url?: string
        arch?: string
        kind?: string
        size?: int64
}

#HostedAppDesired: {
        name: string
        dir?: string
        cmd?: string
        expose?: string
        port?: int
        autostart: bool
        purge?: bool
        envKeys?: [...string]
        secrets?: [...string]
        artifacts?: [...#HostedAppDesiredArtifact]
}

#HostedAppExit: {
        kind: string
        code: int
        at: int64
}

#HostedAppExposure: {
        mode: string
        bind?: string
        address?: string
        tokenRequired: bool
}

#HostedAppObserved: {
        state: string
        startedAt?: int64
        restarts?: int
        lastExit?: #HostedAppExit
        nextStartAt?: int64
        port?: int
        autostart?: bool
        exposure?: #HostedAppExposure
}

#HostedAppDrift: {
        state: string
        detail?: string
}

#HostedAppView: {
        name: string
        desired?: #HostedAppDesired
        observed?: #HostedAppObserved
        drift?: #HostedAppDrift
        actions?: [...string]
}

#HostedAppSupervisor: {
        reachable: bool
        version?: string
        redactionSpecVersion?: int
}

#HostedAppListResult: {
        deviceId: string
        configVersion: int
        observedAt: int64
        stale: bool
        supervisor?: #HostedAppSupervisor
        apps: [...#HostedAppView]
}

#HostedAppDetailResult: {
        deviceId: string
        configVersion: int
        observedAt: int64
        stale: bool
        app: #HostedAppView
}

// The device's APP_LIST payload, before the server wraps it in a view.
#HostedAppSnapshotApp: {
        name: string
        state: string
        startedAt?: int64
        restarts?: int
        lastExit?: #HostedAppExit
        nextStartAt?: int64
        port?: int
        autostart?: bool
        exposure?: #HostedAppExposure
}

#HostedAppSnapshot: {
        observedAt: int64
        apps: [...#HostedAppSnapshotApp]
}

#HostedAppLogsResult: {
        app: string
        lines?: int
        truncated?: bool
        redacted?: bool
        redactions?: int
        output?: string
        observedAt?: int64
        dispatchId?: string
        status?: string
        error?: string
}

#HostedAppEvent: {
        id: string
        app: string
        type: string
        at: int64
        actor: string
        actorId?: string
        dispatchId?: string
        pid?: int
        exitKind?: string
        exitCode?: int
        nextStartAt?: int64
        detail?: string
}

#HostedAppEventsResult: {
        app: string
        events: [...#HostedAppEvent]
        nextBefore?: string
        observedAt?: int64
        truncated?: bool
        status?: string
        dispatchId?: string
}

#HostedAppEnvVar: {
        key: string
        value?: string
        secret?: bool
        source?: string
}

#HostedAppEnvResult: {
        app: string
        vars?: [...#HostedAppEnvVar]
        redacted?: bool
        redactions?: int
        status?: string
        dispatchId?: string
}

#HostedAppEnvWriteVar: {
        key: string
        value?: string
        secret?: bool
}

#SetHostedAppEnvRequest: {
        vars: [...#HostedAppEnvWriteVar]
        restart?: *bool
}

#HostedAppEnvWriteResult: {
        app: string
        status?: string
        dispatchId?: string
        restarted?: bool
        applied?: bool
}

#HostedAppSettingsDefaults: {
        envApplyMode: string
        envStepUpMode: string
}

#HostedAppSettings: {
        app: string
        envApplyMode: string
        envStepUpMode: string
        defaults?: #HostedAppSettingsDefaults
        canEdit?: bool
}

#PatchHostedAppSettingsRequest: {
        envApplyMode?: *string
        envStepUpMode?: *string
}

#HostedAppControlResult: {
        dispatchId: string
        command: string
        app: string
        status: string
        delivery?: string
}

#HostedAppExposeRequest: {
        bind?: *string
}

#HostedAppExposeResult: {
        app: string
        mode?: string
        bind?: string
        address?: string
        tokenRequired?: bool
        token?: string
        status?: string
        dispatchId?: string
}

#HostedAppRefreshResult: {
        deviceId: string
        configVersion: int
        observedAt: int64
        stale: bool
        supervisor?: #HostedAppSupervisor
        apps: [...#HostedAppView]
}
