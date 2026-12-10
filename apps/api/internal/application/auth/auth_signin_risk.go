package auth

import (
	"context"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/shared"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/signin"
)

// signInLookback bounds how far back the new-IP and new-country rules look.
const signInLookback = 90 * 24 * time.Hour

// SignInRisk is what changed about a sign-in relative to the account's history.
type SignInRisk struct {
	NewIP      bool
	NewCountry bool
}

// ComputeSignInRisk compares a sign-in with the account's recent history. A
// first sign-in, or a history that has never carried an IP or country, is not a
// risk: there is nothing to compare against yet.
func ComputeSignInRisk(previous []signin.Event, ipAddress, countryCode string) SignInRisk {
	risk := SignInRisk{}
	if len(previous) == 0 {
		return risk
	}

	if ipAddress != "" {
		seen := false
		risk.NewIP = true
		for _, event := range previous {
			if event.IPAddress == "" {
				continue
			}
			seen = true
			if event.IPAddress == ipAddress {
				risk.NewIP = false
				break
			}
		}
		if !seen {
			risk.NewIP = false
		}
	}

	if countryCode != "" {
		seen := false
		risk.NewCountry = true
		for _, event := range previous {
			if event.CountryCode == "" {
				continue
			}
			seen = true
			if event.CountryCode == countryCode {
				risk.NewCountry = false
				break
			}
		}
		if !seen {
			risk.NewCountry = false
		}
	}

	return risk
}

// SetSignInRepository wires the sign-in history used by the risk rules.
func (s *AuthService) SetSignInRepository(repo signin.Repository) {
	s.signInRepo = repo
}

// recordSignIn appends the event and writes a security-activity entry when the
// IP or country is new for this account. It is best-effort: a history write must
// never fail a login that has already succeeded.
func (s *AuthService) recordSignIn(ctx context.Context, userID, method, ipAddress, userAgent string) {
	if s.signInRepo == nil {
		return
	}

	if method == "" {
		method = "password"
	}
	countryCode := signin.CountryFrom(ctx)
	now := time.Now()

	previous, err := s.signInRepo.Recent(ctx, userID, now.Add(-signInLookback))
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to read sign-in history", "user_id", userID, "error", err)
		}

		return
	}

	risk := ComputeSignInRisk(previous, ipAddress, countryCode)

	if err := s.signInRepo.Record(ctx, signin.Event{
		ID:          shared.GenerateID(),
		UserID:      userID,
		Method:      method,
		IPAddress:   ipAddress,
		UserAgent:   userAgent,
		CountryCode: countryCode,
		CreatedAt:   now,
	}); err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to record sign-in event", "user_id", userID, "error", err)
		}
	}

	if !risk.NewIP && !risk.NewCountry {
		return
	}

	message := "Signed in from a new IP address"
	metadata := map[string]string{"method": method, "ip": ipAddress}
	if risk.NewCountry {
		message = "Signed in from a new country"
		metadata["country"] = countryCode
	}

	if s.auditLogger != nil {
		s.auditLogger.Record(ctx, audit.ActionLoginSuccess, "session", "", message, metadata)
	}
}
