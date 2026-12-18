// Package notification holds the notification vocabulary shared by the service
// that decides to batch a message and the store that holds it.
package notification

import "time"

// DigestItem is one notification waiting for its digest window to close.
type DigestItem struct {
	CreatedAt time.Time
	ID        string
	UserID    string
	OrgID     string
	EventType string
	Title     string
	Body      string
}

// DigestDue names one member whose window has closed, and how long that window
// is, so the flusher can select exactly the rows that are due.
type DigestDue struct {
	UserID string
	Window time.Duration
}
