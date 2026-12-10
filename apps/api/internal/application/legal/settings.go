package legal

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/mail"
	"net/url"
	"strings"
	"time"
)

// instanceAdminSettingsKey is the row in the generic settings table that holds
// the deployment instance admin's legal identity. It is separate from the
// documents: the identity changes rarely and applies to every published version.
const instanceAdminSettingsKey = "legal.instance_admin"

var (
	ErrInvalidContactEmail = errors.New("enter a valid contact email address")
	ErrInvalidDPALink      = errors.New("the data processing addendum link must be an http or https URL")
)

// InstanceAdmin is the legal identity of the deployment's instance admin, shown
// on the public legal page and the consent screen. Every field is optional so a
// deployment can publish documents before filling it in, but the templates make
// the gaps obvious.
type InstanceAdmin struct {
	Name         string `json:"name"`
	ContactEmail string `json:"contact_email"`
	Jurisdiction string `json:"jurisdiction"`
	DPALink      string `json:"dpa_link"`
	UpdatedAt    int64  `json:"updated_at"`
}

// Configured reports whether any instance admin detail has been set.
func (a InstanceAdmin) Configured() bool {
	return a.Name != "" || a.ContactEmail != "" || a.Jurisdiction != "" || a.DPALink != ""
}

// SettingsStore is the narrow slice of the settings repository this service
// needs, so a nil store (tests, partial wiring) yields defaults.
type SettingsStore interface {
	GetSetting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error
}

// SettingsService reads and writes the instance admin identity.
type SettingsService struct {
	store SettingsStore
}

// NewSettingsService creates the service.
func NewSettingsService(store SettingsStore) *SettingsService {
	return &SettingsService{store: store}
}

// Get returns the instance admin, or the empty default when none has been saved.
func (s *SettingsService) Get(ctx context.Context) (InstanceAdmin, error) {
	if s == nil || s.store == nil {
		return InstanceAdmin{}, nil
	}

	raw, err := s.store.GetSetting(ctx, instanceAdminSettingsKey)
	if err != nil {
		return InstanceAdmin{}, err
	}
	if raw == "" {
		return InstanceAdmin{}, nil
	}

	var admin InstanceAdmin
	if err := json.Unmarshal([]byte(raw), &admin); err != nil {
		// A corrupt row must not hide the legal documents. The empty default is
		// the behaviour of a deployment that never set the identity.
		slog.Default().Warn("legal instance admin settings are not valid JSON; using defaults", "error", err)

		return InstanceAdmin{}, nil
	}

	return admin, nil
}

// Set validates and persists the instance admin identity.
func (s *SettingsService) Set(ctx context.Context, next InstanceAdmin) (InstanceAdmin, error) {
	next.Name = strings.TrimSpace(next.Name)
	next.ContactEmail = strings.TrimSpace(next.ContactEmail)
	next.Jurisdiction = strings.TrimSpace(next.Jurisdiction)
	next.DPALink = strings.TrimSpace(next.DPALink)

	if next.ContactEmail != "" {
		address, err := mail.ParseAddress(next.ContactEmail)
		if err != nil || address.Address != next.ContactEmail {
			return InstanceAdmin{}, ErrInvalidContactEmail
		}
	}
	if next.DPALink != "" {
		parsed, err := url.Parse(next.DPALink)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return InstanceAdmin{}, ErrInvalidDPALink
		}
	}

	next.UpdatedAt = time.Now().UTC().UnixMilli()

	if s == nil || s.store == nil {
		return next, nil
	}

	encoded, err := json.Marshal(next)
	if err != nil {
		return InstanceAdmin{}, err
	}
	if err := s.store.SetSetting(ctx, instanceAdminSettingsKey, string(encoded)); err != nil {
		return InstanceAdmin{}, err
	}

	return next, nil
}
