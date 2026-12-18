// Package geo turns an IP address into a coarse location using an offline
// MaxMind database. It is optional: a deployment without a database has no geo
// signal, and callers fall back to a heuristic.
package geo

import (
	"fmt"
	"net"

	"github.com/oschwald/maxminddb-golang"
)

// Location is a resolved point. Latitude and Longitude are degrees; Country is
// the ISO code when the database carries one.
type Location struct {
	Latitude  float64
	Longitude float64
	Country   string
}

// Resolver looks up one address. ok is false when the database has no entry.
type Resolver interface {
	Lookup(ip string) (Location, bool)
}

// maxmindResolver reads the City or Country database.
type maxmindResolver struct {
	db *maxminddb.Reader
}

// Open opens a MaxMind database. An empty path returns a nil resolver, which
// callers treat as "no geo signal".
func Open(path string) (Resolver, error) {
	if path == "" {
		return nil, nil
	}
	reader, err := maxminddb.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open geo database: %w", err)
	}

	return &maxmindResolver{db: reader}, nil
}

func (r *maxmindResolver) Lookup(address string) (Location, bool) {
	ip := net.ParseIP(address)
	if ip == nil {
		return Location{}, false
	}
	var record struct {
		Location struct {
			Latitude  float64 `maxminddb:"latitude"`
			Longitude float64 `maxminddb:"longitude"`
		} `maxminddb:"location"`
		Country struct {
			ISOCode string `maxminddb:"iso_code"`
		} `maxminddb:"country"`
	}
	if err := r.db.Lookup(ip, &record); err != nil {
		return Location{}, false
	}
	if record.Location.Latitude == 0 && record.Location.Longitude == 0 {
		return Location{}, false
	}

	return Location{
		Latitude: record.Location.Latitude, Longitude: record.Location.Longitude,
		Country: record.Country.ISOCode,
	}, true
}
