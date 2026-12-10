package updater

import (
	"sync"
	"time"
)

// ProgressEvent is one stage transition of an asset install.
type ProgressEvent struct {
	At     time.Time `json:"at"`
	Stage  string    `json:"stage"`
	Detail string    `json:"detail,omitempty"`
}

// DownloadProgress is one device's in-flight asset install or OTA download.
//
// It started as download bytes only. Asset installs now report a stage as well
// (checking, downloading, verifying, extracting, ready/skipped/failed/paused) and
// the detail that goes with it, so a console can show what is happening rather
// than just a percentage.
type DownloadProgress struct {
	UpdatedAt       time.Time       `json:"-"`
	DeviceID        string          `json:"deviceId"`
	Filename        string          `json:"filename"`
	Stage           string          `json:"stage,omitempty"`
	Kind            string          `json:"kind,omitempty"`
	Name            string          `json:"name,omitempty"`
	Version         string          `json:"version,omitempty"`
	Detail          string          `json:"detail,omitempty"`
	Events          []ProgressEvent `json:"events,omitempty"`
	BytesLoaded     int64           `json:"bytesLoaded"`
	TotalBytes      int64           `json:"totalBytes"`
	ReportedPercent int             `json:"reportedPercent"`
}

// maxProgressEvents caps the per-device event ring so a long download cannot grow
// the store without bound.
const maxProgressEvents = 60

// Percent is the download's completion, 0..100. Byte counts win when known; a
// stage report that carries only a percentage is used otherwise. A zero
// TotalBytes (the size was not sent) reports 0 rather than dividing by zero.
func (p DownloadProgress) Percent() int {
	if p.TotalBytes > 0 {
		pct := int(p.BytesLoaded * 100 / p.TotalBytes)
		if pct > 100 {
			return 100
		}
		if pct < 0 {
			return 0
		}

		return pct
	}

	if p.ReportedPercent > 100 {
		return 100
	}
	if p.ReportedPercent < 0 {
		return 0
	}

	return p.ReportedPercent
}

// ProgressStore keeps the latest progress per device.
//
// In-memory and deliberately not durable: this answers "how far along is this
// device's install right now", which is meaningless after a restart, and a device
// re-reports on its next tick. A device that stops reporting is swept by age, so a
// crashed install does not sit frozen at 40% forever.
type ProgressStore struct {
	byID map[string]DownloadProgress
	now  func() time.Time
	ttl  time.Duration
	mu   sync.Mutex
}

// NewProgressStore creates a store. A zero ttl takes the default.
func NewProgressStore(ttl time.Duration) *ProgressStore {
	if ttl <= 0 {
		ttl = DefaultProgressTTL
	}

	return &ProgressStore{
		byID: make(map[string]DownloadProgress),
		ttl:  ttl,
		now:  time.Now,
	}
}

// Record stores the latest byte progress for a device, replacing any prior entry.
//
// Progress is monotonic in practice but not enforced: a device that restarts its
// download legitimately reports a lower byte count, and refusing that would leave
// the server showing a number the device has moved past.
func (s *ProgressStore) Record(deviceID, filename string, loaded, total int64) {
	if deviceID == "" {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	entry := s.byID[deviceID]
	entry.DeviceID = deviceID
	if filename != "" {
		entry.Filename = filename
	}
	entry.BytesLoaded = loaded
	entry.TotalBytes = total
	entry.ReportedPercent = -1
	entry.UpdatedAt = s.now()
	s.byID[deviceID] = entry
}

// StageReport is the non-byte part of an asset-install progress report.
type StageReport struct {
	DeviceID string
	Stage    string
	Kind     string
	Name     string
	Version  string
	Detail   string
	Percent  int
}

// RecordStage stores an asset-install stage for a device. A changed stage appends
// an event so the console can show the whole sequence, not just the latest line.
func (s *ProgressStore) RecordStage(report StageReport) {
	if report.DeviceID == "" {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	entry := s.byID[report.DeviceID]
	stageChanged := report.Stage != "" && (entry.Stage != report.Stage || entry.Detail != report.Detail)
	entry.DeviceID = report.DeviceID
	if report.Stage != "" {
		entry.Stage = report.Stage
	}
	if report.Kind != "" {
		entry.Kind = report.Kind
	}
	if report.Name != "" {
		entry.Name = report.Name
		entry.Filename = report.Name
	}
	if report.Version != "" {
		entry.Version = report.Version
	}
	entry.Detail = report.Detail
	if report.Percent >= 0 {
		entry.ReportedPercent = report.Percent
	}
	entry.UpdatedAt = s.now()

	if stageChanged {
		entry.Events = append(entry.Events, ProgressEvent{
			At:     entry.UpdatedAt,
			Stage:  report.Stage,
			Detail: report.Detail,
		})
		if len(entry.Events) > maxProgressEvents {
			entry.Events = entry.Events[len(entry.Events)-maxProgressEvents:]
		}
	}

	s.byID[report.DeviceID] = entry
}

// Get returns the live progress for a device. The second result is false when the
// device has no current progress — either it never reported one, or the last report
// is older than the TTL and has been swept.
func (s *ProgressStore) Get(deviceID string) (DownloadProgress, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.byID[deviceID]
	if !ok {
		return DownloadProgress{}, false
	}

	if s.now().Sub(entry.UpdatedAt) > s.ttl {
		delete(s.byID, deviceID)

		return DownloadProgress{}, false
	}

	return entry, true
}

// List returns every live entry, newest first. Used by the console's progress page,
// which shows all active installs rather than one device at a time.
func (s *ProgressStore) List() []DownloadProgress {
	s.mu.Lock()
	defer s.mu.Unlock()

	cutoff := s.now().Add(-s.ttl)
	out := make([]DownloadProgress, 0, len(s.byID))
	for id, entry := range s.byID {
		if entry.UpdatedAt.Before(cutoff) {
			delete(s.byID, id)
			continue
		}
		out = append(out, entry)
	}

	// Newest first, so the page's top row is the most recent activity.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].UpdatedAt.After(out[j-1].UpdatedAt); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}

	return out
}

// Sweep removes every entry older than the TTL and returns how many were dropped.
func (s *ProgressStore) Sweep() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	cutoff := s.now().Add(-s.ttl)
	dropped := 0

	for id, entry := range s.byID {
		if entry.UpdatedAt.Before(cutoff) {
			delete(s.byID, id)
			dropped++
		}
	}

	return dropped
}

// DefaultProgressTTL is how long a report stays live without a refresh.
//
// Two minutes: long enough that a slow 64 MB download on a bad link is not swept
// between its (frequent) reports, short enough that a device which stops reporting
// stops showing as downloading.
const DefaultProgressTTL = 2 * time.Minute
