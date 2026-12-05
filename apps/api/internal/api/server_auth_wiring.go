package api

import appsvc "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/auth"

// getAuthService returns the AuthService the REST guards (step-up, session
// checks) are built from, or nil when the auth handlers are not wired.
func (s *Server) getAuthService() *appsvc.AuthService {
	if s.authHandlers != nil {
		return s.authHandlers.AuthService
	}

	return nil
}
