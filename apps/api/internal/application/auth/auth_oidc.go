package auth

import (
	"context"
	"errors"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/shared"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/oidc"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// ErrOIDCAccountNotFound means the identity is unknown and the organisation has
// automatic provisioning disabled.
var ErrOIDCAccountNotFound = errors.New("no account is linked to this identity and automatic provisioning is disabled")

// SetOIDCRepository wires the per-organisation identity mappings.
func (s *AuthService) SetOIDCRepository(repo oidc.Repository) {
	s.oidcRepo = repo
}

// FindOrCreateOIDCUser resolves an external identity to an account. The same
// identity is reused across sign-ins; an existing account with the same email is
// linked rather than duplicated. A new account is created only when allowCreate
// is true.
func (s *AuthService) FindOrCreateOIDCUser(ctx context.Context, issuer, subject, email, name string, allowCreate bool) (*OAuthResult, error) {
	if s.oidcRepo != nil {
		userID, err := s.oidcRepo.FindIdentity(ctx, issuer, subject)
		if err == nil {
			existing, findErr := s.userRepo.FindByID(ctx, userID)
			if findErr != nil {
				return nil, findErr
			}

			return &OAuthResult{User: existing, IsNew: false}, nil
		}
		if !errors.Is(err, oidc.ErrNotFound) {
			return nil, err
		}
	}

	existing, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil && !errors.Is(err, user.ErrNotFound) {
		return nil, err
	}
	if existing != nil {
		if s.oidcRepo != nil {
			if err := s.oidcRepo.SaveIdentity(ctx, issuer, subject, existing.ID, email); err != nil {
				return nil, err
			}
		}

		return &OAuthResult{User: existing, IsNew: false}, nil
	}
	if !allowCreate {
		return nil, ErrOIDCAccountNotFound
	}

	now := time.Now()
	created := &user.User{
		ID:            shared.GenerateID(),
		Email:         email,
		Name:          name,
		EmailVerified: true,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := s.userRepo.Create(ctx, created); err != nil {
		return nil, err
	}
	if s.oidcRepo != nil {
		if err := s.oidcRepo.SaveIdentity(ctx, issuer, subject, created.ID, email); err != nil {
			return nil, err
		}
	}

	return &OAuthResult{User: created, IsNew: true}, nil
}
