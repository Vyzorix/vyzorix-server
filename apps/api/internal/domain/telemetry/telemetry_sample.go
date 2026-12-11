package telemetry

import "context"

// Sample is one telemetry frame captured for persistence. It exists so the
// ingest path can hand frames to a batch writer without the writer depending on
// the WebSocket layer.
type Sample struct {
	DeviceID string
	// OrgID routes the sample to its organisation's shard. Empty means the
	// writer must resolve it from the device (single-shard or test callers).
	OrgID string
	Raw   []byte
	Frame TelemetryFrame
}

// BatchSaver is implemented by repositories that can persist several samples in
// one transaction. Ingest uses it when available and falls back to per-row Save.
type BatchSaver interface {
	SaveBatch(ctx context.Context, samples []Sample) error
}
