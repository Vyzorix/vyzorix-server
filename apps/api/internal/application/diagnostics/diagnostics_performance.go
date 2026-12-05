package diagnostics

import "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/telemetry"

// performanceFromTelemetry maps the latest raw telemetry frame to the
// diagnostics performance section. Every field is optional: a device that does
// not report a metric leaves it zero and the console shows "—".
func performanceFromTelemetry(frame telemetry.TelemetryFrame) *HTTPPerformanceInfo {
	return &HTTPPerformanceInfo{
		RiskTier:                  frame.RiskTier,
		NetworkTransports:         frame.NetworkTransports,
		BatteryHealth:             frame.BatteryHealth,
		CPUPct:                    frame.CPUPct,
		Load1:                     frame.Load1,
		Load5:                     frame.Load5,
		Load15:                    frame.Load15,
		MemoryPercent:             frame.MemoryPct,
		AppHeapPercent:            frame.AppHeapPct,
		GPUPercent:                frame.GPUPct,
		BatteryTempC:              frame.BatteryTempC,
		NetworkUtilizationPercent: frame.NetworkUtilizationPct,
		MemoryUsedBytes:           frame.MemoryUsedBytes,
		MemoryTotalBytes:          frame.MemoryTotalBytes,
		NativeHeapUsedBytes:       frame.NativeHeapUsedBytes,
		NetworkRxBps:              frame.NetworkRxBps,
		NetworkTxBps:              frame.NetworkTxBps,
		ContainerRxBps:            frame.ContainerRxBps,
		ContainerTxBps:            frame.ContainerTxBps,
		ContainerRxErrors:         frame.ContainerRxErrors,
		ContainerTxErrors:         frame.ContainerTxErrors,
		ContainerRxDropped:        frame.ContainerRxDropped,
		ContainerTxDropped:        frame.ContainerTxDropped,
		CPUCores:                  frame.CPUCores,
		BatteryLevel:              frame.BatteryLevel,
		RiskScore:                 frame.RiskScore,
		GPUAvailable:              frame.GPUAvailable,
		BatteryCharging:           frame.BatteryCharging,
		NetworkConnected:          frame.NetworkConnected,
		CpuAvailable:              frame.CpuAvailable,
		LoadAvailable:             frame.LoadAvailable,
		ContainerNetworkAvailable: frame.ContainerNetworkAvailable,
		SelinuxAvailable:          frame.SelinuxAvailable,
		Latitude:                  frame.Latitude,
		Longitude:                 frame.Longitude,
		LocationAccuracyM:         frame.LocationAccuracyM,
		LocationProvider:          frame.LocationProvider,
		LocationAt:                frame.LocationAt,
		LocationAvailable:         frame.LocationAvailable,
		LocationCountry:           frame.LocationCountry,
		LocationArea:              frame.LocationArea,
		ThermalStatus:             frame.ThermalStatus,
		ThermalHeadroom:           frame.ThermalHeadroom,
		StorageDataFreeBytes:      frame.StorageDataFreeBytes,
		StorageDataTotalBytes:     frame.StorageDataTotalBytes,
		StorageEmulatedFreeBytes:  frame.StorageEmulatedFreeBytes,
		StorageEmulatedTotalBytes: frame.StorageEmulatedTotalBytes,
		PowerSaveMode:             frame.PowerSaveMode,
		DeviceIdleMode:            frame.DeviceIdleMode,
		Interactive:               frame.Interactive,
		DisplayWidthPx:            frame.DisplayWidthPx,
		DisplayHeightPx:           frame.DisplayHeightPx,
		DisplayDensityDpi:         frame.DisplayDensityDpi,
		DisplayRefreshRateHz:      frame.DisplayRefreshRateHz,
		LowRamDevice:              frame.LowRamDevice,
		DeviceLocked:              frame.DeviceLocked,
		RootDetected:              frame.RootDetected,
		SELinuxEnforcing:          frame.SELinuxEnforcing,
		Emulator:                  frame.Emulator,
		BatteryPlugged:            frame.BatteryPlugged,
		BatteryTechnology:         frame.BatteryTechnology,
		BatteryChargeCounterUah:   frame.BatteryChargeCounterUah,
		BatteryEnergyCounterNwh:   frame.BatteryEnergyCounterNwh,
		MemoryCachedBytes:         frame.MemoryCachedBytes,
		MemoryBuffersBytes:        frame.MemoryBuffersBytes,
		MemorySlabBytes:           frame.MemorySlabBytes,
		MemoryDirtyBytes:          frame.MemoryDirtyBytes,
		MemoryWritebackBytes:      frame.MemoryWritebackBytes,
		GCCount:                   frame.GCCount,
		GCTimeMs:                  frame.GCTimeMs,
		PSSBytes:                  frame.PSSBytes,
		RSSBytes:                  frame.RSSBytes,
		ThreadCount:               frame.ThreadCount,
		ProcessReadBytes:          frame.ProcessReadBytes,
		ProcessWriteBytes:         frame.ProcessWriteBytes,
		NetworkMetered:            frame.NetworkMetered,
		WifiRssiDbm:               frame.WifiRssiDbm,
		WifiFrequencyMhz:          frame.WifiFrequencyMhz,
		AppStorageAvailable:       frame.AppStorageAvailable,
		UIDNetworkAvailable:       frame.UIDNetworkAvailable,
		UIDNetworkRxBytes:         frame.UIDNetworkRxBytes,
		UIDNetworkTxBytes:         frame.UIDNetworkTxBytes,
		InstalledAppsAvailable:    frame.InstalledAppsAvailable,
		InstalledAppCount:         frame.InstalledAppCount,
		WifiIdentityAvailable:     frame.WifiIdentityAvailable,
		WifiSsid:                  frame.WifiSsid,
		WifiBssid:                 frame.WifiBssid,
		IPAddresses:               frame.IPAddresses,
		DNSServers:                frame.DNSServers,
		CpuCorePercent:            frame.CpuCorePercent,
		CpuFreqKHz:                frame.CpuFreqKHz,
		ThermalZones:              toHTTPThermalZones(frame.ThermalZones),
		NetworkInterfaces:         toHTTPNetworkInterfaces(frame.NetworkInterfaces),
		AppStorage:                toHTTPAppStorage(frame.AppStorage),
		InstalledApps:             frame.InstalledApps,
	}
}

// recommendationsFor turns the latest sample into ordered, actionable advice.
// The actions are the Android CLI commands that gather more data, so the console
// can offer "get more data" without inventing an endpoint.
// recommendationsFor turns the latest sample into ordered, actionable advice.
// The actions are the Android CLI commands that gather more data, so the console
// can offer "get more data" without inventing an endpoint.
func recommendationsFor(frame telemetry.TelemetryFrame) []HTTPRecommendation {
	var out []HTTPRecommendation

	add := func(code, severity, title, detail string, actions ...string) {
		out = append(out, HTTPRecommendation{
			Code:     code,
			Severity: severity,
			Title:    title,
			Detail:   detail,
			Actions:  actions,
		})
	}

	addPressureAdvice(frame, add)
	addNetworkAdvice(frame, add)
	addCapacityAdvice(frame, add)
	addPlatformAdvice(frame, add)

	return out
}

// addPressureAdvice reports CPU, memory, heap and temperature pressure.
func addPressureAdvice(frame telemetry.TelemetryFrame, add func(code, severity, title, detail string, actions ...string)) {
	if frame.CPUPct >= 90 {
		add("cpu_high", "critical", "CPU is saturated",
			"The device is spending almost all of its CPU. Commands and the terminal will feel slow.",
			"load_average", "process_list")
	} else if frame.CPUPct >= 70 {
		add("cpu_high", "warning", "CPU is under heavy load",
			"CPU use is high. Check what is running before sending more work.",
			"load_average", "process_list")
	}

	if frame.MemoryPct >= 90 {
		add("memory_high", "critical", "Memory is nearly exhausted",
			"Available RAM is almost gone; the app may be killed or the container may stall.",
			"memory_info", "process_list")
	} else if frame.MemoryPct >= 75 {
		add("memory_high", "warning", "Memory use is high",
			"RAM use is elevated. Check the process list for a runaway app.",
			"memory_info", "process_list")
	}

	if frame.AppHeapPct >= 95 {
		add("app_heap_high", "critical", "App heap is nearly full",
			"The agent's heap is close to its limit and may be killed.",
			"memory_info", "logcat")
	} else if frame.AppHeapPct >= 80 {
		add("app_heap_high", "warning", "App heap is growing",
			"The agent's heap is above 80% of its maximum.",
			"memory_info")
	}

	if frame.BatteryTempC >= 45 || frame.ThermalTemp >= 45 {
		add("thermal_high", "critical", "Device is overheating",
			"Battery temperature is at the critical line. Reduce load and check charging.",
			"battery", "process_list")
	} else if frame.BatteryTempC >= 40 || frame.ThermalTemp >= 40 {
		add("thermal_high", "warning", "Device is hot",
			"Battery temperature is elevated; sustained load may throttle the device.",
			"battery", "process_list")
	}

	if frame.BatteryHealth != "" && frame.BatteryLevel > 0 {
		if frame.BatteryLevel <= 10 {
			add("battery_low", "critical", "Battery is critically low",
				"Charge the device now; it may shut down without warning.",
				"battery")
		} else if frame.BatteryLevel <= 20 {
			add("battery_low", "warning", "Battery is low",
				"Charge the device to keep it available for commands and the terminal.",
				"battery")
		}
	}
}

// addNetworkAdvice reports link saturation and packet-loss conditions.
func addNetworkAdvice(frame telemetry.TelemetryFrame, add func(code, severity, title, detail string, actions ...string)) {
	if frame.NetworkUtilizationPct >= 90 {
		add("network_high", "critical", "Network link is saturated",
			"Traffic is using almost the whole link; commands may time out.",
			"net", "net ifaces")
	} else if frame.NetworkUtilizationPct >= 70 {
		add("network_high", "warning", "Network link is busy",
			"Traffic is high relative to the link speed.",
			"net", "net ifaces")
	}

	networkDrops := int64(0)
	for _, iface := range frame.NetworkInterfaces {
		networkDrops += iface.RxDropped + iface.TxDropped
	}
	if networkDrops > 0 {
		add("network_drops", "warning", "Network packets are being dropped",
			"One or more interfaces reported dropped packets; check Wi-Fi/cellular and the interface stats.",
			"net ifaces", "net")
	}

	containerFaults := frame.ContainerRxErrors + frame.ContainerTxErrors +
		frame.ContainerRxDropped + frame.ContainerTxDropped
	if containerFaults > 0 {
		add("container_network_errors", "warning", "Container network errors",
			"The container's shared interfaces reported errors or dropped packets.",
			"net ifaces", "container_status")
	}

	if !frame.GPUAvailable {
		add("gpu_unavailable", "info", "GPU metrics are unavailable",
			"This platform does not expose an unprivileged GPU counter; the console cannot report GPU load.",
			"cpu_info")
	}
}

// addCapacityAdvice reports storage, thermal-throttle and long-running-load conditions.
func addCapacityAdvice(frame telemetry.TelemetryFrame, add func(code, severity, title, detail string, actions ...string)) {
	if frame.StorageDataTotalBytes > 0 {
		freePercent := float64(frame.StorageDataFreeBytes) * 100 / float64(frame.StorageDataTotalBytes)
		if freePercent <= 5 {
			add("storage_low", "critical", "Storage is critically full",
				"The data partition is almost full; writes, updates and the container can fail.",
				"process_list", "logcat")
		} else if freePercent <= 10 {
			add("storage_low", "warning", "Storage is filling up",
				"The data partition is below 10% free.",
				"process_list")
		}
	}

	if frame.ThermalStatus >= 4 {
		add("thermal_throttled", "critical", "Device is thermally throttled",
			"The platform reports a critical thermal status; the CPU is being throttled.",
			"battery", "process_list")
	} else if frame.ThermalStatus >= 3 {
		add("thermal_throttled", "warning", "Device is thermally throttled",
			"The platform reports a severe thermal status.",
			"battery", "load_average")
	} else if frame.ThermalHeadroom >= 0.9 {
		add("thermal_headroom", "warning", "Thermal headroom is low",
			"The device is close to its thermal limit.",
			"battery", "load_average")
	}

	if frame.PowerSaveMode {
		add("power_save_mode", "info", "Battery saver is on",
			"Power save mode can defer background work and slow commands.",
			"battery")
	}

	if frame.ThreadCount > 300 {
		add("thread_count_high", "warning", "Thread count is high",
			"The agent process holds an unusually large number of threads.",
			"process_list", "logcat")
	}

	if frame.WifiRssiDbm != 0 && frame.WifiRssiDbm < -80 {
		add("wifi_weak", "warning", "Wi-Fi signal is weak",
			"The Wi-Fi RSSI is below -80 dBm; commands may time out.",
			"net ifaces", "net")
	}
}

// addPlatformAdvice reports the capability flags the console cannot otherwise infer.
func addPlatformAdvice(frame telemetry.TelemetryFrame, add func(code, severity, title, detail string, actions ...string)) {
	if frame.LowRamDevice {
		add("low_ram", "info", "This is a low-RAM device",
			"The platform flags the device as low-RAM, so memory pressure is expected.",
			"memory_info")
	}

	if frame.RootDetected {
		add("root_detected", "info", "Device appears rooted",
			"A su binary or test-keys build was detected; the device posture is elevated.",
			"process_list")
	}

	if frame.Emulator {
		add("emulator", "info", "Running on an emulator",
			"Metrics come from an emulator, not physical hardware.",
			"cpu_info")
	}

	if !frame.CpuAvailable {
		add("cpu_unavailable", "info", "CPU metrics are unavailable",
			"This platform does not expose /proc/stat to apps; CPU load cannot be read without root.",
			"cpu_info")
	}

	if !frame.ContainerNetworkAvailable {
		add("container_network_unavailable", "info", "Container network metrics are unavailable",
			"This platform does not expose /proc/net/dev to apps; per-interface traffic cannot be read.",
			"net ifaces", "container_status")
	}

	if frame.RiskTier == string(telemetry.RiskTierHigh) || frame.RiskTier == string(telemetry.RiskTierCritical) {
		add("risk_high", "warning", "Device health needs attention",
			"The server-computed risk tier is high. Review the metrics above and collect logs if the cause is unclear.",
			"process_list", "logcat")
	}
}

func toHTTPThermalZones(in []telemetry.ThermalZone) []HTTPThermalZone {
	if len(in) == 0 {
		return nil
	}
	out := make([]HTTPThermalZone, len(in))
	for i, zone := range in {
		out[i] = HTTPThermalZone{Name: zone.Name, TempC: zone.TempC}
	}
	return out
}

func toHTTPNetworkInterfaces(in []telemetry.NetworkInterfaceStats) []HTTPNetworkInterface {
	if len(in) == 0 {
		return nil
	}
	out := make([]HTTPNetworkInterface, len(in))
	for i, iface := range in {
		out[i] = HTTPNetworkInterface{
			Name: iface.Name, RxBytes: iface.RxBytes, TxBytes: iface.TxBytes,
			RxErrors: iface.RxErrors, TxErrors: iface.TxErrors,
			RxDropped: iface.RxDropped, TxDropped: iface.TxDropped,
		}
	}
	return out
}

func toHTTPAppStorage(in []telemetry.AppStorageStats) []HTTPAppStorage {
	if len(in) == 0 {
		return nil
	}
	out := make([]HTTPAppStorage, len(in))
	for i, app := range in {
		out[i] = HTTPAppStorage{
			PackageName: app.PackageName, DataBytes: app.DataBytes,
			CacheBytes: app.CacheBytes, CodeBytes: app.CodeBytes,
		}
	}
	return out
}
