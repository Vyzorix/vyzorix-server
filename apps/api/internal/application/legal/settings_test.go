package legal

import (
	"context"
	"errors"
	"testing"
)

type settingsStore struct {
	values map[string]string
	err    error
}

func (s *settingsStore) GetSetting(_ context.Context, key string) (string, error) {
	if s.err != nil {
		return "", s.err
	}

	return s.values[key], nil
}

func (s *settingsStore) SetSetting(_ context.Context, key, value string) error {
	if s.err != nil {
		return s.err
	}
	if s.values == nil {
		s.values = map[string]string{}
	}
	s.values[key] = value

	return nil
}

func TestSettingsDefaultsWhenUnset(t *testing.T) {
	service := NewSettingsService(&settingsStore{})

	instanceAdmin, err := service.Get(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if instanceAdmin.Configured() {
		t.Fatalf("expected an empty instance admin, got %+v", instanceAdmin)
	}
}

func TestSettingsTrimsAndPersists(t *testing.T) {
	store := &settingsStore{}
	service := NewSettingsService(store)

	saved, err := service.Set(context.Background(), InstanceAdmin{
		Name:         "  Acme Devices  ",
		ContactEmail: " legal@acme.example ",
		Jurisdiction: "  England and Wales ",
		DPALink:      " https://acme.example/dpa ",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if saved.Name != "Acme Devices" || saved.ContactEmail != "legal@acme.example" {
		t.Fatalf("expected trimmed values, got %+v", saved)
	}
	if saved.UpdatedAt == 0 {
		t.Fatal("expected an updated_at")
	}

	reloaded, err := service.Get(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reloaded.Name != "Acme Devices" || reloaded.Jurisdiction != "England and Wales" {
		t.Fatalf("expected persisted instance admin, got %+v", reloaded)
	}
}

func TestSettingsRejectsInvalidContactEmail(t *testing.T) {
	service := NewSettingsService(&settingsStore{})

	if _, err := service.Set(context.Background(), InstanceAdmin{ContactEmail: "not-an-email"}); !errors.Is(err, ErrInvalidContactEmail) {
		t.Fatalf("expected ErrInvalidContactEmail, got %v", err)
	}
	if _, err := service.Set(context.Background(), InstanceAdmin{ContactEmail: "Name <legal@acme.example>"}); !errors.Is(err, ErrInvalidContactEmail) {
		t.Fatalf("a display-name address must be rejected, got %v", err)
	}
}

func TestSettingsRejectsNonHTTPDPALink(t *testing.T) {
	service := NewSettingsService(&settingsStore{})

	for _, link := range []string{"javascript:alert(1)", "ftp://acme.example/dpa", "not a url"} {
		if _, err := service.Set(context.Background(), InstanceAdmin{DPALink: link}); !errors.Is(err, ErrInvalidDPALink) {
			t.Fatalf("%q: expected ErrInvalidDPALink, got %v", link, err)
		}
	}
}

func TestSettingsFallsBackOnCorruptJSON(t *testing.T) {
	store := &settingsStore{values: map[string]string{instanceAdminSettingsKey: "{"}}
	service := NewSettingsService(store)

	instanceAdmin, err := service.Get(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if instanceAdmin.Configured() {
		t.Fatalf("expected defaults for a corrupt row, got %+v", instanceAdmin)
	}
}

func TestSettingsPropagatesStoreFailure(t *testing.T) {
	service := NewSettingsService(&settingsStore{err: errors.New("storage down")})

	if _, err := service.Get(context.Background()); err == nil {
		t.Fatal("expected a read error")
	}
	if _, err := service.Set(context.Background(), InstanceAdmin{Name: "Acme"}); err == nil {
		t.Fatal("expected a write error")
	}
}

func TestSettingsWithoutAStoreStillNormalizes(t *testing.T) {
	service := NewSettingsService(nil)

	saved, err := service.Set(context.Background(), InstanceAdmin{Name: " Acme "})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if saved.Name != "Acme" {
		t.Fatalf("expected normalization without a store, got %+v", saved)
	}
}
