// Package alert provides the alerting application services: rule CRUD and the
// evaluator that advances rule instances against estate metrics.
package alert

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/alert"
)

// DefaultWindowSeconds is the observation window for windowed metrics
// (command_failure_rate); offline metrics are point-in-time.
const DefaultWindowSeconds = 3600

// LabelSeries is one labeled observation of a metric. NoData marks a series
// whose window carried no signal at all (e.g. zero commands); an empty label
// set is the estate-wide aggregate.
type LabelSeries struct {
	Labels map[string]string
	Value  float64
	NoData bool
}

// MetricSource computes org-scoped metric series over the database. It
// mirrors the cross-resource query style of the search service (raw *sql.DB).
//
// Offline metrics fan out one series per device_class plus the unlabeled
// estate aggregate. command_failure_rate reports the aggregate only and flags
// NoData when the window held no commands.
type MetricSource struct {
	db            *sql.DB
	windowSeconds int64
}

// NewMetricSource creates a metric source; windowSeconds <= 0 uses the default.
func NewMetricSource(db *sql.DB, windowSeconds int64) *MetricSource {
	if windowSeconds <= 0 {
		windowSeconds = DefaultWindowSeconds
	}
	return &MetricSource{db: db, windowSeconds: windowSeconds}
}

// Series computes the metric's default fan-out. Callers that evaluate a rule
// should use SeriesFor so the rule's group_by is honoured.
func (s *MetricSource) Series(ctx context.Context, orgID string, metric alert.Metric, now time.Time) ([]*LabelSeries, error) {
	return s.SeriesFor(ctx, orgID, metric, alert.GroupByAuto, now)
}

// SeriesFor computes the labeled series for a metric at the given time and
// applies the rule's fan-out selector.
func (s *MetricSource) SeriesFor(ctx context.Context, orgID string, metric alert.Metric, groupBy alert.GroupBy, now time.Time) ([]*LabelSeries, error) {
	series, err := s.series(ctx, orgID, metric, now)
	if err != nil {
		return nil, err
	}
	switch groupBy {
	case alert.GroupByEstate:
		return estateOnly(series), nil
	case alert.GroupByDeviceClass:
		return groupByDeviceClass(metric, series), nil
	case alert.GroupByDeviceID:
		return s.groupByDeviceID(ctx, orgID, metric, series)
	default:
		return series, nil
	}
}

// estateOnly keeps the unlabeled aggregate.
func estateOnly(series []*LabelSeries) []*LabelSeries {
	for _, item := range series {
		if len(item.Labels) == 0 {
			return []*LabelSeries{item}
		}
	}
	return []*LabelSeries{{Labels: nil, Value: 0, NoData: true}}
}

// groupByDeviceClass collapses a metric to one series per device class. Offline
// metrics already emit class series; telemetry metrics are aggregated with the
// metric's own combine rule.
func groupByDeviceClass(metric alert.Metric, series []*LabelSeries) []*LabelSeries {
	hasDevice := false
	for _, item := range series {
		if item.Labels["device_id"] != "" {
			hasDevice = true
			break
		}
	}
	if !hasDevice {
		classes := make([]*LabelSeries, 0, len(series))
		for _, item := range series {
			if item.Labels["device_class"] != "" {
				classes = append(classes, item)
			}
		}
		if len(classes) > 0 {
			return classes
		}
		return estateOnly(series)
	}

	grouped := make(map[string]float64)
	order := make([]string, 0, len(series))
	for _, item := range series {
		class := item.Labels["device_class"]
		if class == "" || item.NoData {
			continue
		}
		if current, ok := grouped[class]; ok {
			grouped[class] = combineMetricValue(metric, current, item.Value)
		} else {
			grouped[class] = item.Value
			order = append(order, class)
		}
	}
	if len(order) == 0 {
		return estateOnly(series)
	}
	out := make([]*LabelSeries, 0, len(order))
	for _, class := range order {
		out = append(out, &LabelSeries{Labels: map[string]string{"device_class": class}, Value: grouped[class]})
	}
	return out
}

// combineMetricValue mirrors the estate aggregate's per-metric rule.
func combineMetricValue(metric alert.Metric, current, next float64) float64 {
	switch metric {
	case alert.MetricDeviceBatteryPercent, alert.MetricDeviceStorageFreePercent,
		alert.MetricDeviceStorageEmulatedFreePercent, alert.MetricDeviceWifiRssiDbm:
		return math.Min(current, next)
	case alert.MetricDeviceNetworkRxKbps, alert.MetricDeviceNetworkTxKbps,
		alert.MetricDeviceContainerRxKbps, alert.MetricDeviceContainerTxKbps:
		return current + next
	default:
		return math.Max(current, next)
	}
}

// groupByDeviceID keeps telemetry's per-device series and builds per-device
// series for the offline metrics, which otherwise only fan out by class.
func (s *MetricSource) groupByDeviceID(ctx context.Context, orgID string, metric alert.Metric, series []*LabelSeries) ([]*LabelSeries, error) {
	for _, item := range series {
		if item.Labels["device_id"] != "" {
			return series, nil
		}
	}
	switch metric {
	case alert.MetricDeviceOfflineCount, alert.MetricDeviceOfflinePercent:
		return s.offlineByDevice(ctx, orgID, metric == alert.MetricDeviceOfflinePercent)
	default:
		return estateOnly(series), nil
	}
}

func (s *MetricSource) offlineByDevice(ctx context.Context, orgID string, percent bool) ([]*LabelSeries, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, COALESCE(NULLIF(device_class, ''), 'unclassified'), online
		FROM devices
		WHERE organization_id = ?
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var series []*LabelSeries
	for rows.Next() {
		var deviceID, class string
		var online int
		if err := rows.Scan(&deviceID, &class, &online); err != nil {
			return nil, err
		}
		value := 0.0
		if online == 0 {
			if percent {
				value = 100
			} else {
				value = 1
			}
		}
		series = append(series, &LabelSeries{
			Labels: map[string]string{"device_id": deviceID, "device_class": class},
			Value:  value,
		})
	}
	return series, rows.Err()
}

// series computes the metric's default fan-out.
func (s *MetricSource) series(ctx context.Context, orgID string, metric alert.Metric, now time.Time) ([]*LabelSeries, error) {
	switch metric {
	case alert.MetricDeviceOfflineCount:
		return s.countOfflineByClass(ctx, orgID, false)
	case alert.MetricDeviceOfflinePercent:
		return s.countOfflineByClass(ctx, orgID, true)
	case alert.MetricCommandFailureRate:
		return s.commandFailureRate(ctx, orgID, now)
	case alert.MetricCommandSuccessRate, alert.MetricDeviceReportingRate:
		value, noData, err := s.SLISeries(ctx, orgID, metric, s.windowSeconds, now)
		if err != nil {
			return nil, err
		}
		return []*LabelSeries{{Labels: nil, Value: value, NoData: noData}}, nil
	case alert.MetricDeviceCPUPercent, alert.MetricDeviceMemoryPercent, alert.MetricDeviceAppHeapPercent,
		alert.MetricDeviceBatteryPercent, alert.MetricDeviceBatteryTemp, alert.MetricDeviceNetworkUtilPercent,
		alert.MetricDeviceNetworkRxKbps, alert.MetricDeviceNetworkTxKbps,
		alert.MetricDeviceContainerRxKbps, alert.MetricDeviceContainerTxKbps,
		alert.MetricDeviceRiskScore, alert.MetricDeviceThermalStatus, alert.MetricDeviceThermalHeadroom,
		alert.MetricDeviceStorageFreePercent, alert.MetricDeviceStorageEmulatedFreePercent,
		alert.MetricDeviceGCTimeMs, alert.MetricDevicePSSBytes, alert.MetricDeviceThreadCount,
		alert.MetricDeviceWifiRssiDbm:
		return s.telemetrySeries(ctx, orgID, metric)
	}
	return nil, nil
}

// SLISeries computes a service-level indicator as a percentage over an
// arbitrary window. It is used by SLO rules and their preview.
func (s *MetricSource) SLISeries(ctx context.Context, orgID string, metric alert.Metric, windowSeconds int64, now time.Time) (float64, bool, error) {
	if windowSeconds <= 0 {
		windowSeconds = s.windowSeconds
	}
	windowStart := now.Add(-time.Duration(windowSeconds) * time.Second).UnixMilli()

	switch metric {
	case alert.MetricCommandSuccessRate:
		var total, failed int64
		err := s.db.QueryRowContext(ctx, `
			SELECT COUNT(*), COALESCE(SUM(CASE WHEN c.status = 'failed' THEN 1 ELSE 0 END), 0)
			FROM commands c
			JOIN devices d ON c.device_id = d.id
			WHERE d.organization_id = ? AND c.created_at >= ?`, orgID, windowStart,
		).Scan(&total, &failed)
		if err != nil {
			return 0, false, err
		}
		if total == 0 {
			return 0, true, nil
		}
		return float64(total-failed) * 100 / float64(total), false, nil
	case alert.MetricDeviceReportingRate:
		var reporting, total int64
		err := s.db.QueryRowContext(ctx, `
			SELECT COUNT(DISTINCT t.device_id),
				(SELECT COUNT(*) FROM devices WHERE organization_id = ?)
			FROM telemetry t
			JOIN devices d ON d.id = t.device_id
			WHERE d.organization_id = ? AND t.received_at >= ?`, orgID, orgID, windowStart,
		).Scan(&reporting, &total)
		if err != nil {
			return 0, false, err
		}
		if total == 0 {
			return 0, true, nil
		}
		return float64(reporting) * 100 / float64(total), false, nil
	default:
		return 0, true, fmt.Errorf("metric %q is not an SLO metric", metric)
	}
}

func (s *MetricSource) countOfflineByClass(ctx context.Context, orgID string, percent bool) ([]*LabelSeries, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT COALESCE(NULLIF(device_class, ''), 'unclassified'),
			COUNT(*),
			COALESCE(SUM(CASE WHEN online = 0 THEN 1 ELSE 0 END), 0)
		FROM devices
		WHERE organization_id = ?
		GROUP BY device_class
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var series []*LabelSeries
	var totalAll, offlineAll float64
	for rows.Next() {
		var class string
		var total, offline int64
		if err := rows.Scan(&class, &total, &offline); err != nil {
			return nil, err
		}
		value := float64(offline)
		if percent && total > 0 {
			value = value * 100 / float64(total)
		}
		series = append(series, &LabelSeries{
			Labels: map[string]string{"device_class": class},
			Value:  value,
		})
		totalAll += float64(total)
		offlineAll += float64(offline)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// The unlabeled aggregate complements the class breakdown so one rule can
	// still watch the estate as a single series. Percent metrics on an empty
	// estate mark no-data instead of silently zeroing.
	aggregate := &LabelSeries{Labels: nil, Value: offlineAll}
	if percent {
		if totalAll > 0 {
			aggregate.Value = offlineAll * 100 / totalAll
		} else {
			aggregate.NoData = true
		}
	}
	return append(series, aggregate), nil
}

func (s *MetricSource) commandFailureRate(ctx context.Context, orgID string, now time.Time) ([]*LabelSeries, error) {
	windowStart := now.Add(-time.Duration(s.windowSeconds) * time.Second).UnixMilli()
	var total, failed int64
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(CASE WHEN c.status = 'failed' THEN 1 ELSE 0 END), 0)
		FROM commands c
		JOIN devices d ON c.device_id = d.id
		WHERE d.organization_id = ? AND c.created_at >= ?`, orgID, windowStart,
	).Scan(&total, &failed)
	if err != nil {
		return nil, err
	}
	if total == 0 {
		return []*LabelSeries{{Labels: nil, Value: 0, NoData: true}}, nil
	}
	return []*LabelSeries{{Labels: nil, Value: float64(failed) * 100 / float64(total)}}, nil
}

// telemetrySeries evaluates one device metric from the latest telemetry sample
// per device. It emits a per-device series (labels device_id + device_class)
// plus an unlabeled estate aggregate: max for percentages, min for battery, sum
// for byte rates.
type telemetrySample struct {
	cpu, mem, heap, battery, batteryTemp, netUtil, netRx, netTx, contRx, contTx, risk      sql.NullFloat64
	thermalStatus, thermalHeadroom, storageFree, storageTotal, emulatedFree, emulatedTotal sql.NullFloat64
	gcTime, pss, threads, wifiRssi                                                         sql.NullFloat64
}

// telemetrySeries evaluates one device metric from the latest telemetry sample
// per device. It emits a per-device series (labels device_id + device_class)
// plus an unlabeled estate aggregate: max for percentages, min for battery/
// storage/wifi (lower is worse), sum for byte rates.
func (s *MetricSource) telemetrySeries(ctx context.Context, orgID string, metric alert.Metric) ([]*LabelSeries, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.id, COALESCE(NULLIF(d.device_class, ''), 'unclassified'),
			t.cpu_percent, t.memory_percent, t.app_heap_percent, t.battery_level, t.battery_temp_c,
			t.network_utilization_percent, t.network_rx_bps, t.network_tx_bps,
			t.container_rx_bps, t.container_tx_bps, t.risk_score,
			t.thermal_status, t.thermal_headroom,
			t.storage_data_free_bytes, t.storage_data_total_bytes,
			t.storage_emulated_free_bytes, t.storage_emulated_total_bytes,
			json_extract(COALESCE(t.payload, t.frame_data), '$.gcTimeMs'),
			json_extract(COALESCE(t.payload, t.frame_data), '$.pssBytes'),
			json_extract(COALESCE(t.payload, t.frame_data), '$.threadCount'),
			json_extract(COALESCE(t.payload, t.frame_data), '$.wifiRssiDbm')
		FROM devices d
		JOIN telemetry t ON t.id = (
			SELECT id FROM telemetry WHERE device_id = d.id ORDER BY received_at DESC LIMIT 1
		)
		WHERE d.organization_id = ?`, orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var series []*LabelSeries
	var aggregate float64
	count := 0
	for rows.Next() {
		var deviceID, class string
		var sample telemetrySample
		if err := rows.Scan(&deviceID, &class,
			&sample.cpu, &sample.mem, &sample.heap, &sample.battery, &sample.batteryTemp,
			&sample.netUtil, &sample.netRx, &sample.netTx, &sample.contRx, &sample.contTx, &sample.risk,
			&sample.thermalStatus, &sample.thermalHeadroom,
			&sample.storageFree, &sample.storageTotal, &sample.emulatedFree, &sample.emulatedTotal,
			&sample.gcTime, &sample.pss, &sample.threads, &sample.wifiRssi); err != nil {
			return nil, err
		}
		value, ok := telemetryValue(metric, sample)
		if !ok {
			continue
		}
		series = append(series, &LabelSeries{
			Labels: map[string]string{"device_id": deviceID, "device_class": class},
			Value:  value,
		})
		if count == 0 {
			aggregate = value
		} else {
			switch metric {
			case alert.MetricDeviceBatteryPercent, alert.MetricDeviceStorageFreePercent,
				alert.MetricDeviceStorageEmulatedFreePercent, alert.MetricDeviceWifiRssiDbm:
				aggregate = math.Min(aggregate, value)
			case alert.MetricDeviceNetworkRxKbps, alert.MetricDeviceNetworkTxKbps,
				alert.MetricDeviceContainerRxKbps, alert.MetricDeviceContainerTxKbps:
				aggregate += value
			default:
				aggregate = math.Max(aggregate, value)
			}
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if count == 0 {
		return []*LabelSeries{{Labels: nil, Value: 0, NoData: true}}, nil
	}
	return append(series, &LabelSeries{Labels: nil, Value: aggregate}), nil
}

// kbpsValue converts one of the byte-rate samples to kilobits per second.
func kbpsValue(metric alert.Metric, s telemetrySample) (float64, bool) {
	var raw sql.NullFloat64
	switch metric {
	case alert.MetricDeviceNetworkRxKbps:
		raw = s.netRx
	case alert.MetricDeviceNetworkTxKbps:
		raw = s.netTx
	case alert.MetricDeviceContainerRxKbps:
		raw = s.contRx
	case alert.MetricDeviceContainerTxKbps:
		raw = s.contTx
	default:
		return 0, false
	}
	if !raw.Valid {
		return 0, false
	}
	return raw.Float64 * 8 / 1000, true
}

func telemetryValue(metric alert.Metric, s telemetrySample) (float64, bool) {
	read := func(value sql.NullFloat64) (float64, bool) { return value.Float64, value.Valid }
	percent := func(free, total sql.NullFloat64) (float64, bool) {
		if !free.Valid || !total.Valid || total.Float64 <= 0 {
			return 0, false
		}
		return free.Float64 * 100 / total.Float64, true
	}
	switch metric {
	case alert.MetricDeviceCPUPercent:
		return read(s.cpu)
	case alert.MetricDeviceMemoryPercent:
		return read(s.mem)
	case alert.MetricDeviceAppHeapPercent:
		return read(s.heap)
	case alert.MetricDeviceBatteryPercent:
		return read(s.battery)
	case alert.MetricDeviceBatteryTemp:
		return read(s.batteryTemp)
	case alert.MetricDeviceNetworkUtilPercent:
		return read(s.netUtil)
	case alert.MetricDeviceNetworkRxKbps, alert.MetricDeviceNetworkTxKbps,
		alert.MetricDeviceContainerRxKbps, alert.MetricDeviceContainerTxKbps:
		return kbpsValue(metric, s)
	case alert.MetricDeviceRiskScore:
		return read(s.risk)
	case alert.MetricDeviceThermalStatus:
		return read(s.thermalStatus)
	case alert.MetricDeviceThermalHeadroom:
		return read(s.thermalHeadroom)
	case alert.MetricDeviceStorageFreePercent:
		return percent(s.storageFree, s.storageTotal)
	case alert.MetricDeviceStorageEmulatedFreePercent:
		return percent(s.emulatedFree, s.emulatedTotal)
	case alert.MetricDeviceGCTimeMs:
		return read(s.gcTime)
	case alert.MetricDevicePSSBytes:
		return read(s.pss)
	case alert.MetricDeviceThreadCount:
		return read(s.threads)
	case alert.MetricDeviceWifiRssiDbm:
		return read(s.wifiRssi)
	default:
		return 0, false
	}
}
