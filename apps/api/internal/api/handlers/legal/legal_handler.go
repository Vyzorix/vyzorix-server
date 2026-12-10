package legal

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/adapters/response"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	applegal "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/legal"
	domain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/legal"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"

	"github.com/gin-gonic/gin"
)

// Compile-time references for swaggo-annotated openapi DTO types.
var (
	_ openapi.LegalDocument
	_ openapi.LegalDocumentList
	_ openapi.AcceptConsentRequest
	_ openapi.PublishLegalDocumentRequest
	_ openapi.MessageResult
	_ openapi.LegalInstanceAdmin
)

// Handler serves the legal documents and consent endpoints.
type Handler struct {
	service   *applegal.Service
	settings  *applegal.SettingsService
	presenter *response.Presenter
}

// NewHandler creates the handler.
func NewHandler(service *applegal.Service, settings *applegal.SettingsService, presenter *response.Presenter) *Handler {
	return &Handler{service: service, settings: settings, presenter: presenter}
}

func instanceAdminFromSettings(admin applegal.InstanceAdmin) *openapi.LegalInstanceAdmin {
	if !admin.Configured() {
		return nil
	}

	return &openapi.LegalInstanceAdmin{
		Name:         admin.Name,
		ContactEmail: admin.ContactEmail,
		Jurisdiction: admin.Jurisdiction,
		DPALink:      admin.DPALink,
		UpdatedAt:    admin.UpdatedAt,
	}
}

func int64Ptr(value int64) *int64 {
	return &value
}

func toOpenAPI(doc domain.Document) openapi.LegalDocument {
	return openapi.LegalDocument{
		Kind:        doc.Kind,
		Version:     doc.Version,
		Title:       doc.Title,
		BodyMd:      doc.BodyMD,
		BodyHtml:    doc.BodyHTML,
		EffectiveAt: doc.EffectiveAt,
		UpdatedAt:   doc.UpdatedAt,
		PublishedAt: int64Ptr(doc.PublishedAt),
	}
}

// adminDocument adds the facts an administrator needs to decide whether to
// publish: how many active accounts accepted this version, and whether it is
// already in effect.
func (h *Handler) adminDocument(ctx context.Context, doc domain.Document, now int64) openapi.LegalDocument {
	out := toOpenAPI(doc)
	accepted, total, err := h.service.AcceptanceStats(ctx, doc.Kind, doc.Version)
	if err == nil {
		out.AcceptedAccounts = int64Ptr(accepted)
		out.TotalAccounts = int64Ptr(total)
	}
	out.Scheduled = doc.EffectiveAt > now

	return out
}

func (h *Handler) adminDocuments(ctx context.Context, documents []domain.Document) []openapi.LegalDocument {
	now := time.Now().UTC().UnixMilli()
	out := make([]openapi.LegalDocument, 0, len(documents))
	for _, doc := range documents {
		out = append(out, h.adminDocument(ctx, doc, now))
	}

	return out
}

func toOpenAPIList(documents []domain.Document) []openapi.LegalDocument {
	out := make([]openapi.LegalDocument, 0, len(documents))
	for _, doc := range documents {
		out = append(out, toOpenAPI(doc))
	}

	return out
}

// PublicList handles GET /v1/legal.
// @Summary      Current legal documents
// @Description  Returns the current terms and privacy documents, if published
// @Tags         legal
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.LegalDocumentList  "documents"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /legal [get]
func (h *Handler) PublicList(c *gin.Context) {
	ctx := c.Request.Context()
	documents, err := h.service.Current(ctx)
	if err != nil {
		h.presenter.InternalError(c, "failed to read the legal documents")

		return
	}
	admin, err := h.settings.Get(ctx)
	if err != nil {
		h.presenter.InternalError(c, "failed to read the legal instance admin")

		return
	}

	c.JSON(http.StatusOK, openapi.LegalDocumentList{
		Documents:     toOpenAPIList(documents),
		InstanceAdmin: instanceAdminFromSettings(admin),
	})
}

// MyPending handles GET /v1/auth/me/consents.
// @Summary      My pending consents
// @Description  Returns the current legal documents this account has not accepted yet
// @Tags         legal
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.LegalDocumentList  "pending documents"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/me/consents [get]
func (h *Handler) MyPending(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "not authenticated")

		return
	}

	pending, err := h.service.Pending(c.Request.Context(), user.ID)
	if err != nil {
		h.presenter.InternalError(c, "failed to read your consents")

		return
	}

	c.JSON(http.StatusOK, openapi.LegalDocumentList{Documents: toOpenAPIList(pending)})
}

// Accept handles POST /v1/auth/me/consents.
// @Summary      Accept a legal document
// @Description  Records acceptance of the current version of one document
// @Tags         legal
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.AcceptConsentRequest  true  "document and version"
// @Success      200  {object}  openapi.MessageResult  "accepted"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid document"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      409  {object}  openapi.ErrorResponse  "version is not current"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /auth/me/consents [post]
func (h *Handler) Accept(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "not authenticated")

		return
	}

	var req openapi.AcceptConsentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid request")

		return
	}

	err := h.service.Accept(c.Request.Context(), user.ID, req.Kind, req.Version, c.ClientIP(), c.GetHeader("User-Agent"))
	switch {
	case errors.Is(err, applegal.ErrInvalidKind):
		h.presenter.BadRequest(c, "unknown legal document kind")
	case errors.Is(err, applegal.ErrStaleVersion):
		h.presenter.Conflict(c, "that document version is no longer current")
	case err != nil:
		h.presenter.InternalError(c, "failed to record your consent")
	default:
		c.JSON(http.StatusOK, openapi.MessageResult{Message: "accepted"})
	}
}

// AdminList handles GET /v1/instance/legal.
// @Summary      Legal documents
// @Description  Returns the current documents plus every published version with acceptance counts
// @Tags         legal
// @Accept       json
// @Produce      json
// @Success      200  {object}  openapi.LegalDocumentList  "documents and history"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "instance authority required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /instance/legal [get]
func (h *Handler) AdminList(c *gin.Context) {
	ctx := c.Request.Context()
	current, err := h.service.Current(ctx)
	if err != nil {
		h.presenter.InternalError(c, "failed to read the legal documents")

		return
	}
	history, err := h.service.History(ctx, "")
	if err != nil {
		h.presenter.InternalError(c, "failed to read the legal document history")

		return
	}
	admin, err := h.settings.Get(ctx)
	if err != nil {
		h.presenter.InternalError(c, "failed to read the legal instance admin")

		return
	}

	c.JSON(http.StatusOK, openapi.LegalDocumentList{
		Documents:     h.adminDocuments(ctx, current),
		History:       h.adminDocuments(ctx, history),
		InstanceAdmin: instanceAdminFromSettings(admin),
	})
}

// Publish handles PUT /v1/instance/legal/:kind.
// @Summary      Publish a legal document
// @Description  Replaces the current terms or privacy document with a new version
// @Tags         legal
// @Accept       json
// @Produce      json
// @Param        kind  path  string  true  "terms or privacy"
// @Param        body  body  openapi.PublishLegalDocumentRequest  true  "document"
// @Success      200  {object}  openapi.LegalDocument  "published document"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid document"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "instance authority required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /instance/legal/{kind} [put]
func (h *Handler) Publish(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "not authenticated")

		return
	}

	var req openapi.PublishLegalDocumentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid request")

		return
	}

	doc := domain.Document{
		Kind:      c.Param("kind"),
		Version:   req.Version,
		Title:     req.Title,
		BodyMD:    req.BodyMd,
		BodyHTML:  req.BodyHtml,
		UpdatedBy: user.ID,
	}
	if req.EffectiveAt != nil {
		doc.EffectiveAt = *req.EffectiveAt
	}

	published, err := h.service.Publish(c.Request.Context(), doc)
	switch {
	case errors.Is(err, applegal.ErrInvalidKind):
		h.presenter.BadRequest(c, "kind must be terms, privacy, cookies or security")
	case errors.Is(err, applegal.ErrInvalidDocument):
		h.presenter.BadRequest(c, err.Error())
	case errors.Is(err, applegal.ErrVersionExists):
		h.presenter.Conflict(c, err.Error())
	case err != nil:
		h.presenter.InternalError(c, "failed to publish the document")
	default:
		h.presenter.AdminAction(c, user.ID, "legal_document_published", "legal_document", published.Kind, map[string]string{
			"version":      published.Version,
			"effective_at": time.UnixMilli(published.EffectiveAt).UTC().Format(time.RFC3339),
		})
		c.JSON(http.StatusOK, toOpenAPI(published))
	}
}

// UpdateInstanceAdmin handles PUT /v1/instance/legal-admin.
// @Summary      Legal instance admin details
// @Description  Sets the instance admin name, contact, jurisdiction and DPA link shown on the public legal page and the consent screen
// @Tags         legal
// @Accept       json
// @Produce      json
// @Param        body  body  openapi.LegalInstanceAdmin  true  "instance admin"
// @Success      200  {object}  openapi.LegalInstanceAdmin  "updated instance admin"
// @Failure      400  {object}  openapi.ErrorResponse  "invalid contact email or DPA link"
// @Failure      401  {object}  openapi.ErrorResponse  "not authenticated"
// @Failure      403  {object}  openapi.ErrorResponse  "instance authority required"
// @Failure      500  {object}  openapi.ErrorResponse  "internal error"
// @Router       /instance/legal-admin [put]
func (h *Handler) UpdateInstanceAdmin(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		h.presenter.Unauthorized(c, "not authenticated")

		return
	}

	var req openapi.LegalInstanceAdmin
	if err := c.ShouldBindJSON(&req); err != nil {
		h.presenter.BadRequest(c, "invalid request")

		return
	}

	admin, err := h.settings.Set(c.Request.Context(), applegal.InstanceAdmin{
		Name:         req.Name,
		ContactEmail: req.ContactEmail,
		Jurisdiction: req.Jurisdiction,
		DPALink:      req.DPALink,
	})
	switch {
	case errors.Is(err, applegal.ErrInvalidContactEmail), errors.Is(err, applegal.ErrInvalidDPALink):
		h.presenter.BadRequest(c, err.Error())
	case err != nil:
		h.presenter.InternalError(c, "failed to save the legal instance admin")
	default:
		h.presenter.AdminAction(c, user.ID, "legal_instance_admin_changed", "legal_instance_admin", "", nil)
		c.JSON(http.StatusOK, instanceAdminFromSettings(admin))
	}
}
