// Package signin owns the history of successful sign-ins and the context value
// that carries the caller's country from the edge to the session recorder.
package signin

import (
	"context"
	"time"
)

type countryKey struct{}

// WithCountry stores the caller's ISO country code in the request context.
func WithCountry(ctx context.Context, country string) context.Context {
	return context.WithValue(ctx, countryKey{}, country)
}

// CountryFrom returns the caller's ISO country code, or an empty string when the
// edge did not supply one.
func CountryFrom(ctx context.Context) string {
	country, _ := ctx.Value(countryKey{}).(string)

	return country
}

// Event is one successful sign-in.
type Event struct {
	CreatedAt   time.Time
	ID          string
	UserID      string
	Method      string
	IPAddress   string
	UserAgent   string
	CountryCode string
	City        string
	Latitude    float64
	Longitude   float64
}

// Repository is the persistence boundary for sign-in history.
type Repository interface {
	// Record appends one successful sign-in.
	Record(ctx context.Context, event Event) error
	// Recent returns the user's sign-ins since the given time, newest first.
	Recent(ctx context.Context, userID string, since time.Time) ([]Event, error)
}
