// Package facebook is the Graph API client for the Pages publishing surface.
package facebook

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/social"
)

// DefaultVersion pins the Graph API version. Meta keeps a version usable for
// about two years; bump this with the other dependencies.
const DefaultVersion = "v21.0"

// Client talks to the Graph API with one Page token.
type Client struct {
	http      *http.Client
	base      string
	token     string
	pageID    string
	version   string
	pageName  string
	publishID string
	pageToken string
}

// New creates a client for one Page.
func New(token, pageID string) *Client {
	return &Client{
		http:    &http.Client{Timeout: 20 * time.Second},
		base:    "https://graph.facebook.com",
		token:   token,
		pageID:  pageID,
		version: DefaultVersion,
	}
}

type apiEnvelope struct {
	Error *apiError `json:"error,omitempty"`
}

type apiError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    int    `json:"code"`
	Subcode int    `json:"error_subcode"`
	TraceID string `json:"fbtrace_id"`
}

func transientCode(code int) bool {
	switch code {
	case 1, 2, 4, 17, 32, 613:
		return true
	default:
		return false
	}
}

func (c *Client) endpoint(path string, query url.Values) string {
	return c.endpointWithToken(path, query, c.token)
}

func (c *Client) endpointWithToken(path string, query url.Values, token string) string {
	if query == nil {
		query = url.Values{}
	}
	query.Set("access_token", token)

	return fmt.Sprintf("%s/%s/%s?%s", c.base, c.version, strings.TrimPrefix(path, "/"), query.Encode())
}

func (c *Client) do(ctx context.Context, method, path string, form url.Values) (map[string]any, error) {
	return c.doWith(ctx, c.token, method, path, form)
}

func (c *Client) doWith(ctx context.Context, token, method, path string, form url.Values) (map[string]any, error) {
	var body io.Reader
	target := c.endpointWithToken(path, nil, token)
	if method == http.MethodGet && form != nil {
		target = c.endpointWithToken(path, form, token)
	}
	if method != http.MethodGet && form != nil {
		form.Set("access_token", token)
		body = strings.NewReader(form.Encode())
	}

	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	res, err := c.http.Do(req)
	if err != nil {
		return nil, &social.ProviderError{Message: "could not reach Facebook: " + err.Error(), Transient: true}
	}
	defer func() { _ = res.Body.Close() }()

	payload, readErr := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if readErr != nil {
		return nil, &social.ProviderError{Message: "could not read Facebook's response", Transient: true}
	}

	var envelope apiEnvelope
	_ = json.Unmarshal(payload, &envelope)
	if envelope.Error != nil {
		apiErr := envelope.Error

		return nil, &social.ProviderError{
			Code:      apiErr.Code,
			Subcode:   apiErr.Subcode,
			Message:   apiErr.Message,
			TraceID:   apiErr.TraceID,
			Transient: res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 || transientCode(apiErr.Code),
		}
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, &social.ProviderError{
			Code:      res.StatusCode,
			Message:   fmt.Sprintf("Facebook returned HTTP %d", res.StatusCode),
			Transient: res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500,
		}
	}

	var out map[string]any
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil, &social.ProviderError{Message: "Facebook returned an unreadable response", Transient: true}
	}

	return out, nil
}

// Verify checks the token and reads the Page identity.
func (c *Client) Verify(ctx context.Context) (*social.PageInfo, error) {
	out, err := c.do(ctx, http.MethodGet, c.pageID, url.Values{"fields": {"id,name,link"}})
	if err != nil {
		return nil, err
	}

	info := &social.PageInfo{
		ID:   stringValue(out["id"]),
		Name: stringValue(out["name"]),
		Link: stringValue(out["link"]),
	}
	c.pageName = info.Name

	return info, nil
}

// ResolvePage returns the id and token that can publish to the Page.
//
// A system-user token is not a Page token: publishing needs the Page access
// token, and the id that accepts writes can be the Page's assigned id rather
// than the global id the caller stored. The token is resolved once and cached.
func (c *Client) ResolvePage(ctx context.Context) (string, string, error) {
	if c.publishID != "" && c.pageToken != "" {
		return c.publishID, c.pageToken, nil
	}

	// A user token, or an already-assigned Page id, exchanges directly.
	if out, err := c.do(ctx, http.MethodGet, c.pageID, url.Values{"fields": {"id,access_token"}}); err == nil {
		if token := stringValue(out["access_token"]); token != "" {
			id := stringValue(out["id"])
			if id == "" {
				id = c.pageID
			}
			c.publishID, c.pageToken = id, token

			return id, token, nil
		}
	}

	// A system user exposes the Pages assigned to it, each with its own token.
	out, err := c.do(ctx, http.MethodGet, "me/assigned_pages", url.Values{"fields": {"id,name,access_token"}})
	if err != nil {
		return "", "", err
	}
	data, _ := out["data"].([]any)
	var onlyID, onlyToken string
	for _, item := range data {
		page, ok := item.(map[string]any)
		if !ok {
			continue
		}
		token := stringValue(page["access_token"])
		if token == "" {
			continue
		}
		id := stringValue(page["id"])
		name := stringValue(page["name"])
		if id == c.pageID || (c.pageName != "" && name == c.pageName) {
			c.publishID, c.pageToken = id, token

			return id, token, nil
		}
		if len(data) == 1 {
			onlyID, onlyToken = id, token
		}
	}
	if onlyToken != "" {
		c.publishID, c.pageToken = onlyID, onlyToken

		return onlyID, onlyToken, nil
	}

	return "", "", &social.ProviderError{
		Message:   "this token cannot publish to the Page; assign the Page to the system user and regenerate the token",
		Transient: false,
	}
}

// CreatePost publishes a message, optionally with a link or a photo.
func (c *Client) CreatePost(ctx context.Context, in social.PostInput) (*social.PostResult, error) {
	pageID, pageToken, err := c.ResolvePage(ctx)
	if err != nil {
		return nil, err
	}

	form := url.Values{"message": {in.Message}}
	path := pageID + "/feed"

	if in.ImageURL != "" {
		path = pageID + "/photos"
		form = url.Values{"url": {in.ImageURL}, "caption": {in.Message}}
	} else if in.Link != "" {
		form.Set("link", in.Link)
	}

	out, err := c.doWith(ctx, pageToken, http.MethodPost, path, form)
	if err != nil {
		return nil, err
	}
	id := stringValue(out["id"])
	if id == "" {
		return nil, &social.ProviderError{Message: "Facebook did not return a post id", Transient: true}
	}

	result := &social.PostResult{ID: id}
	if meta, err := c.doWith(ctx, pageToken, http.MethodGet, id, url.Values{"fields": {"permalink_url"}}); err == nil {
		result.Permalink = stringValue(meta["permalink_url"])
	}

	return result, nil
}

func stringValue(v any) string {
	s, _ := v.(string)

	return s
}
