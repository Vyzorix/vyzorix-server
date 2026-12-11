package device

// OnlineUpdate is one device's online/offline transition, used by the batched
// status writer so fleet-scale connect storms do not take one transaction each.
type OnlineUpdate struct {
	DeviceID string
	Online   bool
}
