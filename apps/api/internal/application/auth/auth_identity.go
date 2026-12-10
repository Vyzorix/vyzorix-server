package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application"
	userdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/user"
)

// Errors the account-authentication surface maps to distinct responses.
var (
	ErrProviderUnknown       = errors.New("unknown sign-in provider")
	ErrProviderEmailMismatch = errors.New("the provider account's email does not match this account")
	ErrProviderAlreadyLinked = errors.New("that provider account is already linked to another account")
	ErrLastSignInMethod      = errors.New("at least one sign-in method must remain")
)

// LinkedIdentity is which sign-in methods an account currently holds.
type LinkedIdentity struct {
	GitHub      bool
	Google      bool
	HasPassword bool
}

// LinkedIdentity reports the account's current sign-in methods.
func (s *AuthService) LinkedIdentity(ctx context.Context, userID string) (LinkedIdentity, error) {
	account, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return LinkedIdentity{}, err
	}

	return LinkedIdentity{
		GitHub:      account.GitHubID != "",
		Google:      account.GoogleID != "",
		HasPassword: account.HasPassword(),
	}, nil
}

// LinkProvider attaches an OAuth identity to an existing account.
//
// The provider's email must match the account's email. A person who signed in
// with GitHub as alice@example.com must not be able to attach a Google identity
// for a different mailbox to alice's account: the two would then be the same
// principal, and whoever controls the second mailbox would inherit the first.
func (s *AuthService) LinkProvider(ctx context.Context, userID, provider, providerID, providerEmail string) error {
	if providerID == "" {
		return ErrProviderUnknown
	}

	account, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	if !strings.EqualFold(strings.TrimSpace(account.Email), strings.TrimSpace(providerEmail)) {
		return ErrProviderEmailMismatch
	}

	switch normalizeProvider(provider) {
	case "github":
		if account.GitHubID == providerID {
			return nil
		}

		other, findErr := s.userRepo.FindByGitHubID(ctx, providerID)
		if findErr == nil && other != nil && other.ID != userID {
			return ErrProviderAlreadyLinked
		}
		if findErr != nil && !errors.Is(findErr, userdomain.ErrNotFound) {
			return findErr
		}

		return s.userRepo.UpdateGitHubID(ctx, userID, providerID)

	case "google":
		if account.GoogleID == providerID {
			return nil
		}

		other, findErr := s.userRepo.FindByGoogleID(ctx, providerID)
		if findErr == nil && other != nil && other.ID != userID {
			return ErrProviderAlreadyLinked
		}
		if findErr != nil && !errors.Is(findErr, userdomain.ErrNotFound) {
			return findErr
		}

		return s.userRepo.UpdateGoogleID(ctx, userID, providerID)

	default:
		return ErrProviderUnknown
	}
}

// UnlinkProvider removes an OAuth identity from an account.
//
// It refuses the removal that would leave the account with no way to sign in:
// no password and no other provider. Without that guard a user can lock
// themselves out of their own account in one click.
func (s *AuthService) UnlinkProvider(ctx context.Context, userID, provider string) error {
	account, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	normalized := normalizeProvider(provider)

	switch normalized {
	case "github", "google":
	default:
		return ErrProviderUnknown
	}

	connected := (normalized == "github" && account.GitHubID != "") ||
		(normalized == "google" && account.GoogleID != "")
	if !connected {
		return nil
	}

	remaining := 0
	if account.HasPassword() {
		remaining++
	}
	if account.GitHubID != "" && normalized != "github" {
		remaining++
	}
	if account.GoogleID != "" && normalized != "google" {
		remaining++
	}
	if remaining == 0 {
		return ErrLastSignInMethod
	}

	switch normalized {
	case "github":
		return s.userRepo.UpdateGitHubID(ctx, userID, "")
	case "google":
		return s.userRepo.UpdateGoogleID(ctx, userID, "")
	default:
		return ErrProviderUnknown
	}
}

// SetPassword sets the first password on an account, or changes an existing one.
//
// An account created through GitHub or Google has no password, so there is no
// current password to prove. That is safe here because the caller already holds
// an authenticated session; the step-up guard on the route is what proves the
// person at the keyboard is the account holder.
func (s *AuthService) SetPassword(ctx context.Context, userID, currentPassword, newPassword string) error {
	account, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	hadPassword := account.HasPassword()
	if hadPassword {
		if verifyErr := s.passwordHasher.Verify(currentPassword, account.PasswordHash); verifyErr != nil {
			return application.ErrInvalidCredentials
		}
	}

	if validateErr := ValidatePassword(newPassword, DefaultPasswordPolicy); validateErr != nil {
		return fmt.Errorf("%w: %v", application.ErrInvalidInput, validateErr)
	}

	hash, err := s.passwordHasher.Hash(newPassword)
	if err != nil {
		return err
	}

	if err := s.userRepo.UpdatePassword(ctx, userID, hash); err != nil {
		return err
	}

	// Changing an existing password invalidates every session and refresh token,
	// so a credential that was changed because it might be compromised cannot be
	// used by an already-signed-in attacker. The first password on an OAuth-only
	// account has no old credential to invalidate, so that session stays.
	if hadPassword {
		if s.sessionRepo != nil {
			_ = s.LogoutAll(ctx, userID)
		} else {
			_ = s.RevokeAllRefreshTokens(ctx, userID)
		}
	}

	return nil
}

// FindOAuthUser returns the account that already owns this provider identity or
// email, or nil when neither exists. A callback uses it to enforce the
// deployment's registration mode before it creates a brand-new account.
func (s *AuthService) FindOAuthUser(ctx context.Context, provider, providerID, email string) (*userdomain.User, error) {
	switch normalizeProvider(provider) {
	case "github":
		account, err := s.userRepo.FindByGitHubID(ctx, providerID)
		if err == nil {
			return account, nil
		}
		if !errors.Is(err, userdomain.ErrNotFound) {
			return nil, err
		}
	case "google":
		account, err := s.userRepo.FindByGoogleID(ctx, providerID)
		if err == nil {
			return account, nil
		}
		if !errors.Is(err, userdomain.ErrNotFound) {
			return nil, err
		}
	default:
		return nil, ErrProviderUnknown
	}

	account, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, userdomain.ErrNotFound) {
			//nolint:nilnil // A missing account is not an error here; nil means "no identity".
			return nil, nil
		}

		return nil, err
	}

	return account, nil
}

func normalizeProvider(provider string) string {
	return strings.ToLower(strings.TrimSpace(provider))
}
