package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	"github.com/gin-gonic/gin"
)

// maxPrivacyBodyBytes caps the body the guard buffers. The endpoint is
// authenticated, but an unbounded ReadAll is still a memory lever.
const maxPrivacyBodyBytes = 64 << 10

var privacyVisibilityKeys = map[string]struct{}{
	"hide_ip":            {},
	"hide_last_seen":     {},
	"hide_active_status": {},
	"hide_from_audit":    {},
	"hide_email":         {},
	"hide_avatar":        {},
	"hide_role":          {},
	"hide_joined_at":     {},
	"hide_location":      {},
	"hide_terminal":      {},
	"hide_apps":          {},
	"invisible_until":    {},
}

func privacyVisibilityChanged(body []byte) bool {
	var request struct {
		Settings map[string]json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		// The handler rejects malformed JSON with 400, so this cannot become a
		// bypass; it only avoids a pointless challenge for a request that will fail.
		return false
	}
	for key := range request.Settings {
		// encoding/json matches struct tags case-insensitively, so "HIDE_IP" sets
		// the same field as "hide_ip". Comparing keys verbatim would let a caller
		// change visibility without the step-up this guard exists to require.
		if _, ok := privacyVisibilityKeys[strings.ToLower(key)]; ok {
			return true
		}
	}

	return false
}

// forcedPrivacyStepUp returns the guard for a privacy change whose request body
// carries no visibility key (a path-only toggle such as marking a device
// personal). A server without the step-up service refuses rather than skipping
// the proof, matching every other forced step-up.
func (s *Server) forcedPrivacyStepUp() gin.HandlerFunc {
	authService := s.getAuthService()
	if authService == nil {
		return func(c *gin.Context) {
			responses.RespondStructured(c, http.StatusServiceUnavailable, "step-up is not configured")
			c.Abort()
		}
	}

	return middleware.NewStepUpGuard(authService).RequireForced("privacy-change")
}

// privacyStepUpGuard requires a fresh proof for visibility changes. DND-only
// updates pass through: quiet hours are not a visibility control.
func (s *Server) privacyStepUpGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxPrivacyBodyBytes))
		if err != nil {
			responses.RespondStructured(c, http.StatusBadRequest, "invalid request body")
			c.Abort()
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))

		if !privacyVisibilityChanged(body) {
			c.Next()
			return
		}

		authService := s.getAuthService()
		if authService == nil {
			responses.RespondStructured(c, http.StatusServiceUnavailable, "step-up is not configured")
			c.Abort()
			return
		}
		middleware.NewStepUpGuard(authService).RequireForced("privacy-change")(c)
	}
}
