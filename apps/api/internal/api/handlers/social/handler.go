// Package social exposes the org-scoped Facebook Page connection and post
// queue over HTTP.
package social

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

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
	_ openapi.MarketingMediaResult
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
		MediaID:        post.MediaID,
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

// UploadMedia handles POST /v1/marketing/facebook/media.
// @Summary      Upload an image for a Facebook post
// @Description  Stores an image as an unpublished Page photo and returns its media id
// @Tags         marketing
// @Accept       multipart/form-data
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        file  formData  file  true  "image (max 15 MB)"
// @Success      201  {object}  openapi.MarketingMediaResult  "media"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid upload"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/media [post]
func (h *Handler) UploadMedia(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "file is required"))

		return
	}
	const maxUpload = 15 << 20
	if file.Size > maxUpload {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "image is larger than 15 MB"))

		return
	}
	handle, err := file.Open()
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "could not read the upload"))

		return
	}
	defer func() { _ = handle.Close() }()

	data, err := io.ReadAll(io.LimitReader(handle, maxUpload+1))
	if err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeInternalServerError, "could not read the upload"))

		return
	}
	if len(data) > maxUpload {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "image is larger than 15 MB"))

		return
	}
	contentType := file.Header.Get("Content-Type")
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}

	mediaID, err := h.service.UploadMedia(c.Request.Context(), h.actorID(c), file.Filename, contentType, data)
	if err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusCreated, openapi.MarketingMediaResult{MediaID: mediaID})
}

func overviewJSON(o *domain.PageOverview) openapi.MarketingOverview {
	return openapi.MarketingOverview{
		PageID:            o.ID,
		Name:              o.Name,
		Link:              o.Link,
		About:             o.About,
		ProfilePictureURL: o.ProfilePictureURL,
		CoverPictureURL:   o.CoverPictureURL,
		FollowersCount:    o.FollowersCount,
		LikesCount:        o.LikesCount,
		PostCount:         o.PostCount,
	}
}

func feedPostJSON(p domain.FeedPost) openapi.MarketingFeedPost {
	created := int64(0)
	if !p.CreatedAt.IsZero() {
		created = p.CreatedAt.UnixMilli()
	}

	return openapi.MarketingFeedPost{
		ID:           p.ID,
		Message:      p.Message,
		PermalinkURL: p.PermalinkURL,
		Picture:      p.Picture,
		Photos:       p.Photos,
		CreatedTime:  created,
		Shares:       p.Shares,
		Likes:        p.Likes,
		Comments:     p.Comments,
		MyReaction:   p.MyReaction,
	}
}

func storyJSON(s domain.Story) openapi.MarketingStory {
	created := int64(0)
	if !s.CreatedAt.IsZero() {
		created = s.CreatedAt.UnixMilli()
	}
	expires := int64(0)
	if !s.ExpiresAt.IsZero() {
		expires = s.ExpiresAt.UnixMilli()
	}

	return openapi.MarketingStory{
		ID:           s.ID,
		MediaType:    s.MediaType,
		MediaURL:     s.MediaURL,
		PermalinkURL: s.PermalinkURL,
		Caption:      s.Caption,
		CreatedTime:  created,
		ExpiresTime:  expires,
	}
}

func commentJSON(c *domain.Comment) openapi.MarketingComment {
	created := int64(0)
	if !c.CreatedAt.IsZero() {
		created = c.CreatedAt.UnixMilli()
	}

	return openapi.MarketingComment{
		ID:           c.ID,
		PostID:       c.PostID,
		Message:      c.Message,
		Author:       c.Author,
		PermalinkURL: c.PermalinkURL,
		CreatedTime:  created,
		LikeCount:    c.LikeCount,
	}
}

// GetOverview handles GET /v1/marketing/facebook/overview.
// @Summary      Get the Page overview
// @Description  Returns followers, likes and the number of posts
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.MarketingOverview  "overview"
// @Failure      400  {object}  openapi.ErrorResponse  "not connected"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/overview [get]
func (h *Handler) GetOverview(c *gin.Context) {
	overview, err := h.service.Overview(c.Request.Context(), h.actorID(c))
	if err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusOK, overviewJSON(overview))
}

// GetFeed handles GET /v1/marketing/facebook/feed.
// @Summary      List every post on the Page
// @Description  Returns the Page feed, including posts created outside Vyzorix
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        limit  query  int  false  "page size (default 25, max 50)"
// @Param        after  query  string  false  "paging cursor"
// @Success      200  {object}  openapi.MarketingFeedResult  "feed"
// @Failure      400  {object}  openapi.ErrorResponse  "not connected"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/feed [get]
func (h *Handler) GetFeed(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	posts, next, err := h.service.Feed(c.Request.Context(), h.actorID(c), limit, c.Query("after"))
	if err != nil {
		h.fail(c, err)

		return
	}
	items := make([]openapi.MarketingFeedPost, 0, len(posts))
	for _, post := range posts {
		items = append(items, feedPostJSON(post))
	}
	c.JSON(http.StatusOK, openapi.MarketingFeedResult{Posts: items, NextCursor: next})
}

// GetStories handles GET /v1/marketing/facebook/stories.
// @Summary      List the Page's active stories
// @Description  Returns the Page's active stories
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Success      200  {object}  openapi.MarketingStoryListResult  "stories"
// @Failure      400  {object}  openapi.ErrorResponse  "not connected"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/stories [get]
func (h *Handler) GetStories(c *gin.Context) {
	stories, err := h.service.Stories(c.Request.Context(), h.actorID(c))
	if err != nil {
		h.fail(c, err)

		return
	}
	items := make([]openapi.MarketingStory, 0, len(stories))
	for _, story := range stories {
		items = append(items, storyJSON(story))
	}
	c.JSON(http.StatusOK, openapi.MarketingStoryListResult{Stories: items})
}

// CreateStory handles POST /v1/marketing/facebook/stories.
// @Summary      Publish an uploaded photo as a Page story
// @Description  Publishes an uploaded, unpublished Page photo as a story
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        body  body  openapi.MarketingStoryRequest  true  "story"
// @Success      201  {object}  openapi.MarketingStoryResult  "story"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid request"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/stories [post]
func (h *Handler) CreateStory(c *gin.Context) {
	var req openapi.MarketingStoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.fail(c, domain.Invalid("invalid story request"))

		return
	}
	result, err := h.service.CreateStory(c.Request.Context(), h.actorID(c), req.MediaID, req.Caption)
	if err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusCreated, openapi.MarketingStoryResult{ID: result.ID, PermalinkURL: result.Permalink})
}

// GetComments handles GET /v1/marketing/facebook/feed/:postId/comments.
// @Summary      List a post's comments
// @Description  Returns the comments on one Page post
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        postId  path  string  true  "Facebook post ID"
// @Param        limit  query  int  false  "page size (default 50, max 100)"
// @Success      200  {object}  openapi.MarketingCommentListResult  "comments"
// @Failure      400  {object}  openapi.ErrorResponse  "not connected"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/feed/{postId}/comments [get]
func (h *Handler) GetComments(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	comments, err := h.service.Comments(c.Request.Context(), h.actorID(c), c.Param("postId"), limit)
	if err != nil {
		h.fail(c, err)

		return
	}
	items := make([]openapi.MarketingComment, 0, len(comments))
	for i := range comments {
		items = append(items, commentJSON(&comments[i]))
	}
	c.JSON(http.StatusOK, openapi.MarketingCommentListResult{Comments: items})
}

// CreateComment handles POST /v1/marketing/facebook/feed/:postId/comments.
// @Summary      Comment on a post as the Page
// @Description  Adds a comment to a Page post
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        postId  path  string  true  "Facebook post ID"
// @Param        body  body  openapi.MarketingCommentRequest  true  "comment"
// @Success      201  {object}  openapi.MarketingComment  "comment"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/feed/{postId}/comments [post]
func (h *Handler) CreateComment(c *gin.Context) {
	var req openapi.MarketingCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body"))

		return
	}
	comment, err := h.service.CreateComment(c.Request.Context(), h.actorID(c), c.Param("postId"), req.Message)
	if err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusCreated, commentJSON(comment))
}

// DeleteComment handles DELETE /v1/marketing/facebook/comments/:commentId.
// @Summary      Delete a comment
// @Description  Removes a comment from a Page post
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        commentId  path  string  true  "Facebook comment ID"
// @Success      200  {object}  openapi.SuccessResult  "deleted"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/comments/{commentId} [delete]
func (h *Handler) DeleteComment(c *gin.Context) {
	if err := h.service.DeleteComment(c.Request.Context(), h.actorID(c), c.Param("commentId")); err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// LikeComment handles POST /v1/marketing/facebook/comments/:commentId/like.
// @Summary      Like a comment as the Page
// @Description  Adds a like to a comment
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        commentId  path  string  true  "Facebook comment ID"
// @Success      200  {object}  openapi.SuccessResult  "liked"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/comments/{commentId}/like [post]
func (h *Handler) LikeComment(c *gin.Context) {
	if err := h.service.LikeComment(c.Request.Context(), h.actorID(c), c.Param("commentId")); err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// React handles POST /v1/marketing/facebook/feed/:postId/reactions.
// @Summary      React to a post as the Page
// @Description  Adds LIKE, LOVE, WOW, HAHA, SAD or ANGRY
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        postId  path  string  true  "Facebook post ID"
// @Param        body  body  openapi.MarketingReactionRequest  true  "reaction"
// @Success      200  {object}  openapi.SuccessResult  "reacted"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/feed/{postId}/reactions [post]
func (h *Handler) React(c *gin.Context) {
	var req openapi.MarketingReactionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body"))

		return
	}
	if err := h.service.React(c.Request.Context(), h.actorID(c), c.Param("postId"), domain.Reaction(req.Type)); err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// Unreact handles DELETE /v1/marketing/facebook/feed/:postId/reactions.
// @Summary      Remove the Page's reaction
// @Description  Removes LIKE, LOVE, WOW, HAHA, SAD or ANGRY from a post
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        postId  path  string  true  "Facebook post ID"
// @Param        type  query  string  false  "reaction type (default LIKE)"
// @Success      200  {object}  openapi.SuccessResult  "removed"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/feed/{postId}/reactions [delete]
func (h *Handler) Unreact(c *gin.Context) {
	reaction := domain.Reaction(strings.ToUpper(c.DefaultQuery("type", "LIKE")))
	if err := h.service.Unreact(c.Request.Context(), h.actorID(c), c.Param("postId"), reaction); err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// Share handles POST /v1/marketing/facebook/feed/:postId/share.
// @Summary      Share a post to the Page
// @Description  Creates a link post on the Page's feed
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        postId  path  string  true  "Facebook post ID"
// @Param        body  body  openapi.MarketingShareRequest  true  "optional message"
// @Success      201  {object}  openapi.MarketingShareResult  "share"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/feed/{postId}/share [post]
func (h *Handler) Share(c *gin.Context) {
	var req openapi.MarketingShareRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body"))

		return
	}
	result, err := h.service.Share(c.Request.Context(), h.actorID(c), c.Param("postId"), req.Message)
	if err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusCreated, openapi.MarketingShareResult{PostID: result.ID, PermalinkURL: result.Permalink})
}

// UpdateExternalPost handles PATCH /v1/marketing/facebook/feed/:postId.
// @Summary      Edit any post on the Page
// @Description  Updates the message of a post, including posts created outside Vyzorix
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        postId  path  string  true  "Facebook post ID"
// @Param        body  body  openapi.MarketingExternalPostUpdateRequest  true  "message"
// @Success      200  {object}  openapi.SuccessResult  "updated"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/feed/{postId} [patch]
func (h *Handler) UpdateExternalPost(c *gin.Context) {
	var req openapi.MarketingExternalPostUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewServerError(apperrors.CodeValidationFailed, "invalid request body"))

		return
	}
	if err := h.service.UpdateExternalPost(c.Request.Context(), h.actorID(c), c.Param("postId"), req.Message); err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
}

// DeleteExternalPost handles DELETE /v1/marketing/facebook/feed/:postId.
// @Summary      Delete any post on the Page
// @Description  Deletes a post, including posts created outside Vyzorix
// @Tags         marketing
// @Accept       json
// @Produce      json
// @Param        X-Organization-ID  header  string  true  "Organization ID"
// @Param        postId  path  string  true  "Facebook post ID"
// @Success      200  {object}  openapi.SuccessResult  "deleted"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid input"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /marketing/facebook/feed/{postId} [delete]
func (h *Handler) DeleteExternalPost(c *gin.Context) {
	if err := h.service.DeleteExternalPost(c.Request.Context(), h.actorID(c), c.Param("postId")); err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusOK, openapi.SuccessResult{Success: true})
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
	conn, err := h.service.Connection(c.Request.Context(), h.actorID(c))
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
	conn, err := h.service.Connect(c.Request.Context(), h.actorID(c), appsocial.ConnectionInput{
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
	if err := h.service.Disconnect(c.Request.Context(), h.actorID(c)); err != nil {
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
	result, err := h.service.Test(c.Request.Context(), h.actorID(c))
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
	posts, err := h.service.ListPosts(c.Request.Context(), h.actorID(c), limit)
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
	post, err := h.service.CreatePost(c.Request.Context(), h.actorID(c), appsocial.NewPost{
		Body:        req.Body,
		LinkURL:     req.LinkURL,
		ImageURL:    req.ImageURL,
		MediaID:     req.MediaID,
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
	post, err := h.service.UpdatePost(c.Request.Context(), h.actorID(c), c.Param("id"), appsocial.PostPatch{
		Body:        req.Body,
		LinkURL:     req.LinkURL,
		ImageURL:    req.ImageURL,
		MediaID:     req.MediaID,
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
	if err := h.service.DeletePost(c.Request.Context(), h.actorID(c), c.Param("id")); err != nil {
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
	post, err := h.service.PostNow(c.Request.Context(), h.actorID(c), c.Param("id"))
	if err != nil {
		h.fail(c, err)

		return
	}
	c.JSON(http.StatusOK, postJSON(post))
}
