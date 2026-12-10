package storage

import (
	"context"
	"database/sql"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/signin"
)

// SignInRepository stores the sign-in history.
type SignInRepository struct {
	db *sql.DB
}

// NewSignInRepository creates the repository.
func NewSignInRepository(db *sql.DB) *SignInRepository {
	return &SignInRepository{db: db}
}

// Record appends one successful sign-in.
func (r *SignInRepository) Record(ctx context.Context, event signin.Event) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO sign_in_events
			(id, user_id, method, ip_address, user_agent, country_code, city, latitude, longitude, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		event.ID, event.UserID, event.Method, event.IPAddress, event.UserAgent,
		event.CountryCode, event.City, event.Latitude, event.Longitude,
		event.CreatedAt.UnixMilli())

	return err
}

// Recent returns the user's sign-ins since the given time, newest first.
func (r *SignInRepository) Recent(ctx context.Context, userID string, since time.Time) ([]signin.Event, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, method, ip_address, user_agent, country_code, city, latitude, longitude, created_at
		FROM sign_in_events
		WHERE user_id = ? AND created_at >= ?
		ORDER BY created_at DESC`, userID, since.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	events := make([]signin.Event, 0, 16)
	for rows.Next() {
		var (
			event   signin.Event
			lat     sql.NullFloat64
			lon     sql.NullFloat64
			created int64
		)
		if err := rows.Scan(
			&event.ID, &event.UserID, &event.Method, &event.IPAddress, &event.UserAgent,
			&event.CountryCode, &event.City, &lat, &lon, &created,
		); err != nil {
			return nil, err
		}
		if lat.Valid {
			event.Latitude = lat.Float64
		}
		if lon.Valid {
			event.Longitude = lon.Float64
		}
		event.CreatedAt = time.UnixMilli(created).UTC()
		events = append(events, event)
	}

	return events, rows.Err()
}
