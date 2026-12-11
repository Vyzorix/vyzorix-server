package telemetry

import "context"

// RollupReader is implemented by repositories that can serve aggregated
// telemetry for a time range from the rollup tiers.
type RollupReader interface {
	RollupSeries(ctx context.Context, deviceID string, from, to int64, tier string) ([]TelemetryEntry, error)
}

// ChooseRollupTier picks the coarsest tier that still gives useful resolution
// for a range. Raw samples are served directly for the recent window.
func ChooseRollupTier(from, to int64) string {
	span := to - from

	switch {
	case span > 30*24*60*60*1000:
		return "1d"
	case span > 7*24*60*60*1000:
		return "1h"
	case span > 6*60*60*1000:
		return "15m"
	default:
		return "1m"
	}
}
