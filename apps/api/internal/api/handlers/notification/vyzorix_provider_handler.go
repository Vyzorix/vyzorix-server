package notification

import (
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appnotification "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/notifications"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.ProviderConnection
	_ openapi.ProviderConnectionListResult
	_ openapi.ProviderConnectRequest
	_ openapi.ProviderMember
	_ openapi.ProviderMemberListResult
	_ openapi.PagerDutyService
	_ openapi.PagerDutyServiceListResult
	_ openapi.PagerDutyServiceSelection
	_ openapi.DeletedResult
	_ openapi.ErrorResponse
)

// ProviderHandler manages per-member PagerDuty/Opsgenie connections.
type ProviderHandler struct {
	service     *appnotification.ProviderService
	audit       *audit.Logger
	frontendURL string
}

// NewProviderHandler creates a ProviderHandler. frontendURL is where the
// PagerDuty OAuth callback sends the browser back to.
func NewProviderHandler(service *appnotification.ProviderService, auditLogger *audit.Logger, frontendURL string) *ProviderHandler {
	return &ProviderHandler{service: service, audit: auditLogger, frontendURL: strings.TrimRight(frontendURL, "/")}
}

func providerConnectionJSON(connection *notificationdomain.ProviderConnection) openapi.ProviderConnection {
	return openapi.ProviderConnection{
		ID: connection.ID, Provider: string(connection.Provider), Label: connection.Label,
		UserID: connection.UserID, AuthKind: connection.AuthKind,
		AccountName: connection.AccountName, AccountSubdomain: connection.AccountSubdomain,
		ServiceID: connection.ServiceID, ServiceName: connection.ServiceName,
		UserEmail: connection.UserEmail, NeedsService: connection.UsesOAuth() && connection.ServiceID == "",
		CreatedAt: millis(connection.CreatedAt), UpdatedAt: millis(connection.UpdatedAt),
	}
}

// ListMine handles GET /v1/notifications/providers.
// @Summary      List my paging provider connections
// @Description  Returns the signed-in member's PagerDuty/Opsgenie links for the organisation
// @Tags         notifications
// @Produce      json
// @Success      200  {object}  openapi.ProviderConnectionListResult  "connections"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Router       /notifications/providers [get]
func (h *ProviderHandler) ListMine(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzInsufficientPermissions, "authentication required"))
		return
	}
	orgID := middleware.GetOrganizationID(c)
	connections, err := h.service.ListForUser(c.Request.Context(), orgID, user.ID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to list provider connections"))
		return
	}
	items := make([]openapi.ProviderConnection, 0, len(connections))
	for _, connection := range connections {
		items = append(items, providerConnectionJSON(connection))
	}
	c.JSON(http.StatusOK, openapi.ProviderConnectionListResult{Connections: items})
}

// Connect handles POST /v1/notifications/providers/:provider.
// @Summary      Connect a paging provider
// @Description  Verifies and stores the member's provider credential for this organisation
// @Tags         notifications
// @Accept       json
// @Produce      json
// @Param        provider  path  string  true  "pagerduty or opsgenie"
// @Param        body  body  openapi.ProviderConnectRequest  true  "credential"
// @Success      201  {object}  openapi.ProviderConnection  "connection"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid provider or credential"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Router       /notifications/providers/{provider} [post]
func (h *ProviderHandler) Connect(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzInsufficientPermissions, "authentication required"))
		return
	}
	provider := notificationdomain.Provider(c.Param("provider"))
	if !provider.Valid() {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid provider"))
		return
	}
	var req openapi.ProviderConnectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	orgID := middleware.GetOrganizationID(c)
	connection, err := h.service.Connect(c.Request.Context(), orgID, user.ID, provider, req.Secret, req.Label)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, err.Error()))
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionProviderConnected, "provider_connection", connection.ID,
		"Connected "+string(provider), nil)
	c.JSON(http.StatusCreated, providerConnectionJSON(connection))
}

// Disconnect handles DELETE /v1/notifications/providers/:provider.
// @Summary      Disconnect a paging provider
// @Description  Removes the member's provider link for this organisation
// @Tags         notifications
// @Produce      json
// @Param        provider  path  string  true  "pagerduty or opsgenie"
// @Success      200  {object}  openapi.DeletedResult  "deleted confirmation"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid provider"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Router       /notifications/providers/{provider} [delete]
func (h *ProviderHandler) Disconnect(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzInsufficientPermissions, "authentication required"))
		return
	}
	provider := notificationdomain.Provider(c.Param("provider"))
	if !provider.Valid() {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid provider"))
		return
	}
	orgID := middleware.GetOrganizationID(c)
	if err := h.service.Disconnect(c.Request.Context(), orgID, user.ID, provider); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to disconnect provider"))
		return
	}
	h.audit.Record(c.Request.Context(), audit.ActionProviderDisconnected, "provider_connection", user.ID,
		"Disconnected "+string(provider), nil)
	c.JSON(http.StatusOK, openapi.DeletedResult{Deleted: true})
}

// Members handles GET /v1/notifications/providers/:provider/members.
// @Summary      List members connected to a paging provider
// @Description  Returns the org members an admin can select as recipients
// @Tags         notifications
// @Produce      json
// @Param        provider  path  string  true  "pagerduty or opsgenie"
// @Success      200  {object}  openapi.ProviderMemberListResult  "members"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid provider"
// @Router       /notifications/providers/{provider}/members [get]
func (h *ProviderHandler) Members(c *gin.Context) {
	provider := notificationdomain.Provider(c.Param("provider"))
	if !provider.Valid() {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid provider"))
		return
	}
	orgID := middleware.GetOrganizationID(c)
	connections, err := h.service.Members(c.Request.Context(), orgID, provider)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to list provider members"))
		return
	}
	items := make([]openapi.ProviderMember, 0, len(connections))
	for _, connection := range connections {
		items = append(items, openapi.ProviderMember{
			UserID: connection.UserID, Label: connection.Label, Provider: string(connection.Provider),
		})
	}
	c.JSON(http.StatusOK, openapi.ProviderMemberListResult{Members: items})
}

// PagerDutyAuthorize starts the PagerDuty account link.
// @Summary      Link a PagerDuty account
// @Description  Redirects to PagerDuty so the member can authorize the account instead of pasting a routing key
// @Tags         notifications
// @Success      307  {string}  string  "redirect to PagerDuty"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      501  {object}  openapi.ErrorResponse  "PagerDuty OAuth not configured"
// @Param        provider  path  string  true  "pagerduty"
// @Router       /notifications/providers/{provider}/oauth/authorize [get]
func (h *ProviderHandler) PagerDutyAuthorize(c *gin.Context) {
	if !pagerDutyProvider(c) {
		return
	}
	user := middleware.GetUserFromContext(c)
	if user == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzInsufficientPermissions, "authentication required"))
		return
	}
	if !h.service.PagerDutyOAuthConfigured() {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "PagerDuty OAuth is not configured on this server"))
		return
	}
	orgID := middleware.GetOrganizationID(c)
	redirectURL := h.frontendURL + "/profile/notifications/pagerduty"
	authorizeURL, err := h.service.StartPagerDutyOAuth(c.Request.Context(), orgID, user.ID, redirectURL)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "failed to start the PagerDuty link"))
		return
	}
	c.Redirect(http.StatusTemporaryRedirect, authorizeURL)
}

// PagerDutyCallback completes the PagerDuty account link.
// @Summary      PagerDuty OAuth callback
// @Description  Exchanges the authorization code, stores the linked account, and redirects back to the console
// @Tags         notifications
// @Success      307  {string}  string  "redirect back to the console"
// @Param        provider  path  string  true  "pagerduty"
// @Router       /notifications/providers/{provider}/oauth/callback [get]
func (h *ProviderHandler) PagerDutyCallback(c *gin.Context) {
	if !pagerDutyProvider(c) {
		return
	}
	state := c.Query("state")
	code := c.Query("code")
	fallback := h.frontendURL + "/profile/notifications/pagerduty"
	if state == "" {
		c.Redirect(http.StatusTemporaryRedirect, withQuery(fallback, "pagerduty", "error"))
		return
	}
	connection, redirectURL, err := h.service.CompletePagerDutyOAuth(c.Request.Context(), state, code)
	if redirectURL == "" {
		redirectURL = fallback
	}
	if err != nil {
		slog.Warn("pagerduty account link failed", "error", err)
		c.Redirect(http.StatusTemporaryRedirect, withQuery(redirectURL, "pagerduty", "error"))
		return
	}
	if h.audit != nil {
		h.audit.Record(c.Request.Context(), audit.ActionProviderConnected, "provider_connection", connection.ID,
			"Connected pagerduty account "+connection.AccountName, map[string]string{"user_id": connection.UserID})
	}
	c.Redirect(http.StatusTemporaryRedirect, withQuery(redirectURL, "pagerduty", "connected"))
}

// PagerDutyServices handles GET /v1/notifications/providers/pagerduty/services.
// @Summary      List PagerDuty services
// @Description  Returns the services in the member's linked PagerDuty account
// @Tags         notifications
// @Produce      json
// @Param        provider  path  string  true  "pagerduty"
// @Success      200  {object}  openapi.PagerDutyServiceListResult  "services"
// @Failure      400  {object}  openapi.ErrorResponse  "PagerDuty account not linked"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Router       /notifications/providers/{provider}/services [get]
func (h *ProviderHandler) PagerDutyServices(c *gin.Context) {
	if !pagerDutyProvider(c) {
		return
	}
	user := middleware.GetUserFromContext(c)
	if user == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzInsufficientPermissions, "authentication required"))
		return
	}
	orgID := middleware.GetOrganizationID(c)
	services, err := h.service.PagerDutyServices(c.Request.Context(), orgID, user.ID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, err.Error()))
		return
	}
	items := make([]openapi.PagerDutyService, 0, len(services))
	for _, service := range services {
		items = append(items, openapi.PagerDutyService{ID: service.ID, Name: service.Name, HtmlURL: service.HTMLURL})
	}
	c.JSON(http.StatusOK, openapi.PagerDutyServiceListResult{Services: items})
}

// SelectPagerDutyService handles POST /v1/notifications/providers/pagerduty/service.
// @Summary      Choose the PagerDuty service for a linked account
// @Description  Incidents for this member are created on the selected service
// @Tags         notifications
// @Accept       json
// @Produce      json
// @Param        provider  path  string  true  "pagerduty"
// @Param        body  body  openapi.PagerDutyServiceSelection  true  "service"
// @Success      200  {object}  openapi.ProviderConnection  "connection"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid service"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Router       /notifications/providers/{provider}/service [post]
func (h *ProviderHandler) SelectPagerDutyService(c *gin.Context) {
	if !pagerDutyProvider(c) {
		return
	}
	user := middleware.GetUserFromContext(c)
	if user == nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeAuthzInsufficientPermissions, "authentication required"))
		return
	}
	var req openapi.PagerDutyServiceSelection
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body: "+err.Error()))
		return
	}
	orgID := middleware.GetOrganizationID(c)
	connection, err := h.service.SelectPagerDutyService(c.Request.Context(), orgID, user.ID, req.ServiceID)
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, err.Error()))
		return
	}
	c.JSON(http.StatusOK, providerConnectionJSON(connection))
}

// withQuery sets a query parameter on an absolute URL.
func withQuery(rawURL, key, value string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	query := parsed.Query()
	query.Set(key, value)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// pagerDutyProvider rejects the generic :provider routes for any provider
// other than PagerDuty.
func pagerDutyProvider(c *gin.Context) bool {
	if notificationdomain.Provider(c.Param("provider")) != notificationdomain.ProviderPagerDuty {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "provider must be pagerduty"))
		return false
	}
	return true
}
