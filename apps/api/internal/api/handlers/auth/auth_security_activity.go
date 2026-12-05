package auth

import (
	"context"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
)

// SecurityActivitySource is the audit read surface the timeline needs.
type SecurityActivitySource interface {
	List(ctx context.Context, q audit.Query) ([]audit.Entry, error)
}

// SecurityActivityHandler serves the account's recent security events.
type SecurityActivityHandler struct {
	source    SecurityActivitySource
	presenter *response.Presenter
}

// NewSecurityActivityHandler creates a SecurityActivityHandler.
func NewSecurityActivityHandler(source SecurityActivitySource, presenter *response.Presenter) *SecurityActivityHandler {
	return &SecurityActivityHandler{source: source, presenter: presenter}
}

type securityActivityEntry struct {
	CreatedAt    int64  `json:"created_at"`
	Action       string `json:"action"`
	Message      string `json:"message"`
	ResourceType string `json:"resource_type,omitempty"`
	IPAddress    string `json:"ip_address,omitempty"`
	Result       string `json:"result"`
}

type securityActivityResult struct {
	Entries []securityActivityEntry `json:"entries"`
}

// List handles GET /v1/auth/security/activity.
func (h *SecurityActivityHandler) List(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "authentication required")
		return
	}

	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	if h.source == nil {
		h.presenter.OK(c, securityActivityResult{Entries: []securityActivityEntry{}})
		return
	}

	entries, err := h.source.List(c.Request.Context(), audit.Query{
		UserID:  user.ID,
		Actions: audit.SecurityActions(),
		Limit:   limit,
	})
	if err != nil {
		h.presenter.InternalError(c, "could not read security activity")
		return
	}

	out := make([]securityActivityEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, securityActivityEntry{
			CreatedAt:    e.CreatedAt.UnixMilli(),
			Action:       string(e.Action),
			Message:      e.Message,
			ResourceType: e.ResourceType,
			IPAddress:    e.IPAddress,
			Result:       string(e.Result),
		})
	}

	h.presenter.OK(c, securityActivityResult{Entries: out})
}
