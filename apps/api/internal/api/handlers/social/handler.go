// Package social exposes the org-scoped Facebook Page connection and post
// queue over HTTP.
package social

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	appsocial "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/social"
	apperrors "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
	domain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/social"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.MarketingConnection
	_ openapi.MarketingConnectionRequest
	_ openapi.MarketingConnectionTestResult
	_ openapi.MarketingPost
	_ openapi.MarketingPostRequest
	_ openapi.MarketingPostUpdateRequest
	_ openapi.MarketingPostListResult
	_ openapi.MarketingDeletedResult
	_ openapi.ErrorResponse
)

// Handler serves the marketing endpoints.
type Handler struct {
	service *appsocial.Service
}

// NewHandler creates a Handler.
func NewHandler(service *appsocial.Service) *Handler {
	return &Handler{service: service}
}

func connectionJSON(conn *domain.Connection) openapi.MarketingConnection {
	if conn == nil {
		return openapi.MarketingConnection{
			Provider: domain.ProviderFacebook,
			Status:   domain.StatusDisconnected,
		}
	}
	out := openapi.MarketingConnection{
		Provider:     conn.Provider,
		Connected:    conn.Connected(),
		AppID:        conn.AppID,
		PageID:       conn.PageID,
		PageName:     conn.PageName,
		PageLink:     conn.PageLink,
		Status:       conn.Status,
		HasAppSecret: conn.AppSecretEnc != "",
		HasToken:     conn.TokenEnc != "",
		LastError:    conn.LastError,
		ConnectedBy:  conn.ConnectedBy,
		ConnectedAt:  conn.CreatedAt.UnixMilli(),
		UpdatedAt:    conn.UpdatedAt.UnixMilli(),
	}
	if conn.LastCheckedAt != nil {
		out.LastCheckedAt = conn.LastCheckedAt.UnixMilli()
	}

	return out
}

func postJSON(post *domain.Post) openapi.MarketingPost {
	out := openapi.MarketingPost{
		ID:             post.ID,
		OrgID:          post.OrgID,
		Body:           post.Body,
		LinkURL:        post.LinkURL,
		ImageURL:       post.ImageURL,
		Status:         string(post.Status),
		Attempts:       post.Attempts,
		FacebookPostID: post.FacebookPostID,
		PermalinkURL:   post.PermalinkURL,
		Error:          post.LastError,
		CreatedBy:      post.CreatedBy,
		CreatedAt:      post.CreatedAt.UnixMilli(),
		UpdatedAt:      post.UpdatedAt.UnixMilli(),
	}
	if post.ScheduledAt != nil {
		out.ScheduledAt = post.ScheduledAt.UnixMilli()
	}
	if post.PostedAt != nil {
		out.PostedAt = post.PostedAt.UnixMilli()
	}

	return out
}

func (h *Handler) fail(c *gin.Context, err error) {
	var validation *domain.ValidationError
	var provider *domain.ProviderError
	switch {
	case errors.Is(err, domain.ErrConnectionNotFound), errors.Is(err, domain.ErrPostNotFound):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceNotFound, err.Error()))
	case errors.As(err, &validation):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, validation.Message))
	case errors.Is(err, domain.ErrNotConnected), errors.Is(err, domain.ErrEmptyBody):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, err.Error()))
	case errors.Is(err, domain.ErrPostLocked):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeResourceConflict, err.Error()))
	case errors.As(err, &provider):
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, provider.Message))
	default:
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "marketing operation failed"))
	}
}

func (h *Handler) actorID(c *gin.Context) string {
	if user := middleware.GetUserFromContext(c); user != nil {
		return user.ID
	}

	return ""
}

// GetConnection handles GET /v1/marketing/facebook.
// @Summary      Get the Facebook connection
// @Description  Returns the org-scoped Facebook Page connection. Secrets are never returned.
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.MarketingConnection  "connection"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook [get]
func (h *Handler) GetConnection(c *gin.Context) {
	conn, err := h.service.Connection(c.Request.Context(), middleware.GetOrganizationID(c))
	if err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusOK, connectionJSON(conn))
}

// SaveConnection handles PUT /v1/marketing/facebook.
// @Summary      Connect or update the Facebook Page
// @Description  Validates the credentials against Graph API and stores them encrypted
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        body  body  openapi.MarketingConnectionRequest  true  "app and Page credentials"
// @Success      200  {object}  openapi.MarketingConnection  "connection"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid or rejected credentials"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook [put]
func (h *Handler) SaveConnection(c *gin.Context) {
	var req openapi.MarketingConnectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body"))

		return
	}
	conn, err := h.service.Connect(c.Request.Context(), middleware.GetOrganizationID(c), h.actorID(c), appsocial.ConnectionInput{
		AppID:       req.AppID,
		AppSecret:   req.AppSecret,
		PageID:      req.PageID,
		AccessToken: req.AccessToken,
	})
	if err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusOK, connectionJSON(conn))
}

// Disconnect handles DELETE /v1/marketing/facebook.
// @Summary      Disconnect the Facebook Page
// @Description  Removes the stored credentials and unpublished posts
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.MarketingDeletedResult  "disconnected"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook [delete]
func (h *Handler) Disconnect(c *gin.Context) {
	if err := h.service.Disconnect(c.Request.Context(), middleware.GetOrganizationID(c)); err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusOK, openapi.MarketingDeletedResult{Deleted: true})
}

// TestConnection handles POST /v1/marketing/facebook/test.
// @Summary      Test the Facebook connection
// @Description  Calls Graph API with the stored token and records the result
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.MarketingConnectionTestResult  "check result"
// @Failure      400  {object}  openapi.ErrorResponse  "not connected"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/test [post]
func (h *Handler) TestConnection(c *gin.Context) {
	result, err := h.service.Test(c.Request.Context(), middleware.GetOrganizationID(c))
	if err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusOK, openapi.MarketingConnectionTestResult{
		Ok:        result.OK,
		PageID:    result.PageID,
		PageName:  result.PageName,
		CheckedAt: result.CheckedAt.UnixMilli(),
		Error:     result.Error,
	})
}

// ListPosts handles GET /v1/marketing/facebook/posts.
// @Summary      List Facebook posts
// @Description  Returns the org's post queue, newest first
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        limit  query  int  false  "result limit (default 50, max 200)"
// @Success      200  {object}  openapi.MarketingPostListResult  "posts"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/posts [get]
func (h *Handler) ListPosts(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	posts, err := h.service.ListPosts(c.Request.Context(), middleware.GetOrganizationID(c), limit)
	if err != nil {
		h.fail(c, err)

		return
	}
	items := make([]openapi.MarketingPost, 0, len(posts))
	for i := range posts {
		items = append(items, postJSON(&posts[i]))
	}
	c.JSON(http.StatusOK, openapi.MarketingPostListResult{Posts: items})
}

// CreatePost handles POST /v1/marketing/facebook/posts.
// @Summary      Create a Facebook post
// @Description  Stores a draft or a scheduled post
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        body  body  openapi.MarketingPostRequest  true  "post content"
// @Success      201  {object}  openapi.MarketingPost  "created post"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/posts [post]
func (h *Handler) CreatePost(c *gin.Context) {
	var req openapi.MarketingPostRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body"))

		return
	}
	post, err := h.service.CreatePost(c.Request.Context(), middleware.GetOrganizationID(c), h.actorID(c), appsocial.NewPost{
		Body:        req.Body,
		LinkURL:     req.LinkURL,
		ImageURL:    req.ImageURL,
		ScheduledAt: req.ScheduledAt,
	})
	if err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusCreated, postJSON(post))
}

// UpdatePost handles PATCH /v1/marketing/facebook/posts/:id.
// @Summary      Update a Facebook post
// @Description  Edits an unpublished post; send only the fields to change
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "post ID"
// @Param        body  body  openapi.MarketingPostUpdateRequest  true  "fields to change"
// @Success      200  {object}  openapi.MarketingPost  "updated post"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      409  {object}  openapi.ErrorResponse  "post already published"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/posts/{id} [patch]
func (h *Handler) UpdatePost(c *gin.Context) {
	var req openapi.MarketingPostUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body"))

		return
	}
	post, err := h.service.UpdatePost(c.Request.Context(), middleware.GetOrganizationID(c), c.Param("id"), appsocial.PostPatch{
		Body:        req.Body,
		LinkURL:     req.LinkURL,
		ImageURL:    req.ImageURL,
		ScheduledAt: req.ScheduledAt,
	})
	if err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusOK, postJSON(post))
}

// DeletePost handles DELETE /v1/marketing/facebook/posts/:id.
// @Summary      Delete a Facebook post
// @Description  Removes an unpublished post
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "post ID"
// @Success      200  {object}  openapi.MarketingDeletedResult  "deleted"
// @Failure      404  {object}  openapi.ErrorResponse  "not found"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/posts/{id} [delete]
func (h *Handler) DeletePost(c *gin.Context) {
	if err := h.service.DeletePost(c.Request.Context(), middleware.GetOrganizationID(c), c.Param("id")); err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusOK, openapi.MarketingDeletedResult{Deleted: true})
}

// PostNow handles POST /v1/marketing/facebook/posts/:id/post-now.
// @Summary      Publish a Facebook post now
// @Description  Publishes immediately and records the Graph post id and permalink
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        id  path  string  true  "post ID"
// @Success      200  {object}  openapi.MarketingPost  "published post"
// @Failure      400  {object}  openapi.ErrorResponse  "not connected or invalid"
// @Failure      409  {object}  openapi.ErrorResponse  "already published"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/posts/{id}/post-now [post]
func (h *Handler) PostNow(c *gin.Context) {
	post, err := h.service.PostNow(c.Request.Context(), middleware.GetOrganizationID(c), c.Param("id"))
	if err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusOK, postJSON(post))
}
