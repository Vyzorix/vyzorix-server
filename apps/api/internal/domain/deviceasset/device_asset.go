// Package deviceasset is the per-device record of installed release assets.
//
// The device is the authority: it verifies a digest, writes a marker and reports a
// full snapshot. The server stores that snapshot so the console can answer "what is
// on this device" and "which devices are behind" without re-deriving it from
// command history.
package deviceasset

import "context"

// Asset is one asset a device reports as installed.
type Asset struct {
	Kind        string
	Name        string
	Version     string
	SHA256      string
	Arch        string
	State       string
	InstalledAt int64
	ReportedAt  int64
}

// Adoption is how many devices in one organization have a given kind+digest, how
// many have that kind at all, and therefore how many are behind it.
type Adoption struct {
	Kind      string
	SHA256    string
	Installed int
	Total     int
	Behind    int
}

// Repository stores the installed-asset snapshot per device.
type Repository interface {
	// Replace stores the device's full snapshot. Rows for assets the device no
	// longer reports are removed, so a deleted rootfs or a rolled-back asset does
	// not linger as "installed".
	Replace(ctx context.Context, deviceID string, assets []Asset) error
	// ListByDevice returns the stored snapshot, ordered by kind.
	ListByDevice(ctx context.Context, deviceID string) ([]Asset, error)
	// AdoptionByOrganization counts, per kind+digest, how many devices in the
	// organization have that digest and how many have the kind at all.
	AdoptionByOrganization(ctx context.Context, organizationID string) ([]Adoption, error)
}
