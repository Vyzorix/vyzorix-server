// Package origin provides WebSocket origin validation.
package origin

import (
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// Validator validates WebSocket origins against an allowed list.
type Validator struct {
	allowedOrigins map[string]bool
	log            *slog.Logger
	allowWildcard  bool
}

// NewValidator creates a validator with allowed origins from config.
func NewValidator(origins []string) *Validator {
	allowed := make(map[string]bool)
	allowWildcard := false

	for _, origin := range origins {
		origin = strings.TrimSpace(origin)
		if origin == "" {
			continue
		}

		if origin == "*" {
			allowWildcard = true
			continue
		}

		normalized := strings.ToLower(origin)
		allowed[origin] = true
		allowed[normalized] = true
		allowed[strings.ToUpper(origin)] = true
	}

	return &Validator{
		allowedOrigins: allowed,
		allowWildcard:  allowWildcard,
	}
}

// SetLogger sets the logger for security events.
func (v *Validator) SetLogger(log *slog.Logger) {
	v.log = log
}

// Validate checks if the origin is allowed.
func (v *Validator) Validate(origin string) bool {
	if origin == "" {
		return true
	}

	if v.allowWildcard {
		return true
	}

	if v.allowedOrigins[origin] {
		return true
	}

	normalized := strings.ToLower(origin)
	if v.allowedOrigins[normalized] {
		return true
	}

	u, err := url.Parse(origin)
	if err != nil {
		return false
	}

	if u.Scheme == "http" || u.Scheme == "ws" {
		return false
	}

	normalized = strings.ToLower(origin)

	return v.allowedOrigins[normalized]
}

// ValidateWithDetails returns validation result with details for logging.
func (v *Validator) ValidateWithDetails(origin string) (bool, string) {
	if origin == "" {
		return true, "empty origin (non-browser client)"
	}

	if v.allowWildcard {
		return true, "wildcard origin allowed"
	}

	if v.allowedOrigins[origin] {
		return true, "direct match"
	}

	normalized := strings.ToLower(origin)
	if v.allowedOrigins[normalized] {
		return true, "case-insensitive match"
	}

	u, err := url.Parse(origin)
	if err != nil {
		return false, "malformed origin URL"
	}

	if u.Scheme == "http" || u.Scheme == "ws" {
		return false, "non-secure scheme rejected"
	}

	return false, "origin not in allowed list"
}

// SameOrigin reports whether origin names the host the request was addressed to.
// The proxy records the browser-facing host in X-Forwarded-Host (it rewrites Host
// to the API target), so a same-origin browser passes even when the API is behind
// a TLS-terminating proxy. Default ports are normalised so "example.test" and
// "example.test:443" compare equal for an https origin.
func SameOrigin(r *http.Request, origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" {
		return false
	}

	host := r.Header.Get("X-Forwarded-Host")
	if host == "" {
		host = r.Host
	}
	// X-Forwarded-Host may be a comma-separated chain; the first entry is the
	// browser-facing host.
	if i := strings.IndexByte(host, ','); i >= 0 {
		host = strings.TrimSpace(host[:i])
	}
	if host == "" {
		return false
	}

	originPort := u.Port()
	if originPort == "" {
		originPort = defaultPort(u.Scheme)
	}

	forwardedHost, forwardedPort, splitErr := net.SplitHostPort(host)
	if splitErr != nil {
		forwardedHost = host
		forwardedPort = originPort // no port given: assume the origin's default.
	}
	forwardedHost = strings.Trim(forwardedHost, "[]")
	if forwardedPort == "" {
		forwardedPort = originPort
	}

	return strings.EqualFold(u.Hostname(), forwardedHost) && originPort == forwardedPort
}

func defaultPort(scheme string) string {
	switch strings.ToLower(scheme) {
	case "https", "wss":
		return "443"
	case "http", "ws":
		return "80"
	default:
		return ""
	}
}

// CheckOrigin returns a function compatible with gorilla/websocket Upgrader.
func (v *Validator) CheckOrigin() func(*http.Request) bool {
	return func(r *http.Request) bool {
		origin := r.Header.Get("Origin")

		// Same-origin is always safe and is the normal browser case behind the
		// proxy; the allowlist governs cross-origin callers only.
		if origin != "" && SameOrigin(r, origin) {
			return true
		}

		valid, reason := v.ValidateWithDetails(origin)

		if !valid && origin != "" {
			if v.log != nil {
				path := ""
				if r.URL != nil {
					path = r.URL.Path
				}

				v.log.Warn("websocket origin rejected",
					"origin", origin,
					"reason", reason,
					"remoteAddr", r.RemoteAddr,
					"path", path,
				)
			}
		}

		return valid
	}
}

// CheckOriginWithoutLogging returns a function without logging (for testing).
func (v *Validator) CheckOriginWithoutLogging() func(*http.Request) bool {
	return func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin != "" && SameOrigin(r, origin) {
			return true
		}
		return v.Validate(origin)
	}
}

// AllowedOrigins returns a copy of the allowed origins.
func (v *Validator) AllowedOrigins() []string {
	origins := make([]string, 0, len(v.allowedOrigins))
	for origin := range v.allowedOrigins {
		origins = append(origins, origin)
	}

	return origins
}

// IsWildcardAllowed returns whether wildcard origin is configured.
func (v *Validator) IsWildcardAllowed() bool {
	return v.allowWildcard
}
