package auth

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/webauthn"
)

func TestBeginWebAuthnLoginSavesDiscoverableSession(t *testing.T) {
	repo := &fakeWebAuthnRepo{}
	service := NewAuthService(nil, nil, nil, nil, identityHasher{}, time.Hour)
	service.SetWebAuthnRepository(repo)

	assertion, sessionID, err := service.BeginWebAuthnLogin(context.Background(), "http://localhost:3000")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if assertion == nil || len(assertion.Response.Challenge) == 0 {
		t.Fatal("expected a challenge in the assertion")
	}
	if sessionID == "" {
		t.Fatal("expected a ceremony session id")
	}

	session := repo.sessions[sessionID]
	if session == nil {
		t.Fatal("expected the ceremony session to be stored")
	}
	if session.Kind != webauthn.KindLogin {
		t.Fatalf("expected kind %q, got %q", webauthn.KindLogin, session.Kind)
	}
	if session.UserID != "" {
		t.Fatal("a discoverable login session must not name a user before the assertion")
	}
}

func TestFinishWebAuthnLoginRejectsUnknownSession(t *testing.T) {
	service := NewAuthService(nil, nil, nil, nil, identityHasher{}, time.Hour)
	service.SetWebAuthnRepository(&fakeWebAuthnRepo{})

	req := httptest.NewRequest("POST", "/v1/auth/webauthn/login/finish", nil)
	_, err := service.FinishWebAuthnLogin(context.Background(), "missing", req)
	if !errors.Is(err, application.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}
