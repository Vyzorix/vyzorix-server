// Package facebook is the Graph API client for the Pages publishing surface.
package facebook

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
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
	TraceID string `json:"fbtrace_id"`
	Code    int    `json:"code"`
	Subcode int    `json:"error_subcode"`
}

func transientCode(code int) bool {
	switch code {
	case 1, 2, 4, 17, 32, 613:
		return true
	default:
		return false
	}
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
	if (method == http.MethodGet || method == http.MethodDelete) && form != nil {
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

	return c.send(req)
}

func (c *Client) send(req *http.Request) (map[string]any, error) {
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

	switch {
	case in.MediaID != "":
		form.Set("attached_media[0]", fmt.Sprintf(`{"media_fbid":"%s"}`, in.MediaID))
	case in.ImageURL != "":
		path = pageID + "/photos"
		form = url.Values{"url": {in.ImageURL}, "caption": {in.Message}}
	case in.Link != "":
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

// UploadPhoto stores an unpublished Page photo and returns its id. The photo is
// attached when the post is published, so a scheduled post does not depend on a
// file living on the API instance that created it.
func (c *Client) UploadPhoto(ctx context.Context, filename, contentType string, data []byte) (string, error) {
	pageID, pageToken, err := c.ResolvePage(ctx)
	if err != nil {
		return "", err
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	_ = writer.WriteField("published", "false")
	_ = writer.WriteField("access_token", pageToken)

	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="source"; filename="%s"`, strings.ReplaceAll(filename, `"`, "")))
	header.Set("Content-Type", contentType)
	part, err := writer.CreatePart(header)
	if err != nil {
		return "", err
	}
	if _, err = part.Write(data); err != nil {
		return "", err
	}
	if err = writer.Close(); err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/%s/%s/photos", c.base, c.version, pageID), &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	out, err := c.send(req)
	if err != nil {
		return "", err
	}
	id := stringValue(out["id"])
	if id == "" {
		return "", &social.ProviderError{Message: "Facebook did not return a photo id", Transient: true}
	}

	return id, nil
}

// UpdatePost changes the message of a published post.
func (c *Client) UpdatePost(ctx context.Context, facebookPostID, message string) error {
	_, pageToken, err := c.ResolvePage(ctx)
	if err != nil {
		return err
	}
	_, err = c.doWith(ctx, pageToken, http.MethodPost, facebookPostID, url.Values{"message": {message}})

	return err
}

// DeletePost removes a published post from the Page.
func (c *Client) DeletePost(ctx context.Context, facebookPostID string) error {
	_, pageToken, err := c.ResolvePage(ctx)
	if err != nil {
		return err
	}
	_, err = c.doWith(ctx, pageToken, http.MethodDelete, facebookPostID, nil)

	return err
}

// Overview reads the Page's public counters. fan_count is absent on the new
// Pages experience, so the call falls back to followers_count alone.
func (c *Client) Overview(ctx context.Context) (*social.PageOverview, error) {
	pageID, pageToken, err := c.ResolvePage(ctx)
	if err != nil {
		return nil, err
	}

	out, err := c.doWith(ctx, pageToken, http.MethodGet, pageID, url.Values{
		"fields": {"id,name,link,about,followers_count,fan_count,picture.type(large),cover"},
	})
	if err != nil {
		out, err = c.doWith(ctx, pageToken, http.MethodGet, pageID, url.Values{
			"fields": {"id,name,link,about,followers_count,picture.type(large),cover"},
		})
		if err != nil {
			return nil, err
		}
	}

	overview := &social.PageOverview{
		ID:                stringValue(out["id"]),
		Name:              stringValue(out["name"]),
		Link:              stringValue(out["link"]),
		About:             stringValue(out["about"]),
		ProfilePictureURL: nestedString(out["picture"], "data", "url"),
		CoverPictureURL:   nestedString(out["cover"], "source"),
		FollowersCount:    intValue(out["followers_count"]),
		LikesCount:        intValue(out["fan_count"]),
	}

	overview.PostCount = c.countPosts(ctx, pageToken, pageID)

	return overview, nil
}

// countPosts walks the feed up to a small cap. Graph no longer returns a
// summary on the feed edge for the new Pages experience, so the count is the
// number of posts actually listed (capped at 500).
func (c *Client) countPosts(ctx context.Context, pageToken, pageID string) int {
	total := 0
	after := ""
	for page := 0; page < 5; page++ {
		query := url.Values{"fields": {"id"}, "limit": {"100"}}
		if after != "" {
			query.Set("after", after)
		}
		out, err := c.doWith(ctx, pageToken, http.MethodGet, pageID+"/feed", query)
		if err != nil {
			break
		}
		data, _ := out["data"].([]any)
		total += len(data)
		after = nextCursor(out)
		if after == "" || len(data) < 100 {
			break
		}
	}

	return total
}

func nextCursor(out map[string]any) string {
	paging, ok := out["paging"].(map[string]any)
	if !ok {
		return ""
	}
	cursors, ok := paging["cursors"].(map[string]any)
	if !ok {
		return ""
	}

	return stringValue(cursors["after"])
}

// Feed lists the Page's posts, newest first, including posts created outside
// Vyzorix. It returns the next paging cursor, if any.
func (c *Client) Feed(ctx context.Context, limit int, after string) ([]social.FeedPost, string, error) {
	pageID, pageToken, err := c.ResolvePage(ctx)
	if err != nil {
		return nil, "", err
	}
	if limit <= 0 || limit > 50 {
		limit = 25
	}

	query := url.Values{
		"fields": {"id,message,created_time,permalink_url,full_picture,shares,likes.summary(true).limit(0),comments.summary(true).limit(0),attachments{media{image{src}},subattachments{data{media{image{src}}}}}"},
		"limit":  {strconv.Itoa(limit)},
	}
	if after != "" {
		query.Set("after", after)
	}

	out, err := c.doWith(ctx, pageToken, http.MethodGet, pageID+"/feed", query)
	if err != nil {
		return nil, "", err
	}

	posts := make([]social.FeedPost, 0, limit)
	items, _ := out["data"].([]any)
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		photos := feedPhotos(entry)
		posts = append(posts, social.FeedPost{
			ID:           stringValue(entry["id"]),
			Message:      stringValue(entry["message"]),
			PermalinkURL: stringValue(entry["permalink_url"]),
			Picture:      firstNonEmpty(stringValue(entry["full_picture"]), firstOf(photos)),
			Photos:       photos,
			CreatedAt:    timeValue(entry["created_time"]),
			Shares:       summaryCount(entry["shares"], "count"),
			Likes:        summaryCount(entry["likes"], "summary"),
			Comments:     summaryCount(entry["comments"], "summary"),
		})
	}

	return posts, nextCursor(out), nil
}

// Stories lists the Page's active stories.
func (c *Client) Stories(ctx context.Context) ([]social.Story, error) {
	pageID, pageToken, err := c.ResolvePage(ctx)
	if err != nil {
		return nil, err
	}

	out, err := c.doWith(ctx, pageToken, http.MethodGet, pageID+"/stories", url.Values{
		"fields": {"id,media_type,media_url,permalink_url,creation_time,expiration_time,caption"},
		"limit":  {"50"},
	})
	if err != nil {
		return nil, err
	}

	items, _ := out["data"].([]any)
	stories := make([]social.Story, 0, len(items))
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		stories = append(stories, social.Story{
			ID:           stringValue(entry["id"]),
			MediaType:    stringValue(entry["media_type"]),
			MediaURL:     stringValue(entry["media_url"]),
			PermalinkURL: stringValue(entry["permalink_url"]),
			Caption:      stringValue(entry["caption"]),
			CreatedAt:    timeValue(entry["creation_time"]),
			ExpiresAt:    timeValue(entry["expiration_time"]),
		})
	}

	return stories, nil
}

// CreateStory publishes an uploaded Page photo as a story.
func (c *Client) CreateStory(ctx context.Context, mediaID, _ string) (*social.PostResult, error) {
	pageID, pageToken, err := c.ResolvePage(ctx)
	if err != nil {
		return nil, err
	}

	out, err := c.doWith(ctx, pageToken, http.MethodPost, pageID+"/stories", url.Values{
		"photo_id": {mediaID},
	})
	if err != nil {
		return nil, err
	}
	id := stringValue(out["id"])
	if id == "" {
		return nil, &social.ProviderError{Message: "Facebook did not return a story id", Transient: true}
	}

	result := &social.PostResult{ID: id}
	if meta, err := c.doWith(ctx, pageToken, http.MethodGet, id, url.Values{"fields": {"permalink_url"}}); err == nil {
		result.Permalink = stringValue(meta["permalink_url"])
	}

	return result, nil
}

// Comments lists a post's comments.
func (c *Client) Comments(ctx context.Context, postID string, limit int) ([]social.Comment, error) {
	_, pageToken, err := c.ResolvePage(ctx)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	out, err := c.doWith(ctx, pageToken, http.MethodGet, postID+"/comments", url.Values{
		"fields": {"id,message,created_time,from,like_count,permalink_url"},
		"limit":  {strconv.Itoa(limit)},
	})
	if err != nil {
		return nil, err
	}

	comments := make([]social.Comment, 0, limit)
	items, _ := out["data"].([]any)
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		author := ""
		if from, ok := entry["from"].(map[string]any); ok {
			author = stringValue(from["name"])
		}
		comments = append(comments, social.Comment{
			ID:           stringValue(entry["id"]),
			PostID:       postID,
			Message:      stringValue(entry["message"]),
			Author:       author,
			PermalinkURL: stringValue(entry["permalink_url"]),
			CreatedAt:    timeValue(entry["created_time"]),
			LikeCount:    intValue(entry["like_count"]),
		})
	}

	return comments, nil
}

// CreateComment posts a comment as the Page.
func (c *Client) CreateComment(ctx context.Context, postID, message string) (*social.Comment, error) {
	_, pageToken, err := c.ResolvePage(ctx)
	if err != nil {
		return nil, err
	}
	out, err := c.doWith(ctx, pageToken, http.MethodPost, postID+"/comments", url.Values{"message": {message}})
	if err != nil {
		return nil, err
	}
	id := stringValue(out["id"])
	if id == "" {
		return nil, &social.ProviderError{Message: "Facebook did not return a comment id", Transient: true}
	}

	return &social.Comment{ID: id, PostID: postID, Message: message, Author: c.pageName, CreatedAt: time.Now().UTC()}, nil
}

// DeleteComment removes a comment.
func (c *Client) DeleteComment(ctx context.Context, commentID string) error {
	_, pageToken, err := c.ResolvePage(ctx)
	if err != nil {
		return err
	}
	_, err = c.doWith(ctx, pageToken, http.MethodDelete, commentID, nil)

	return err
}

// LikeComment likes a comment as the Page.
func (c *Client) LikeComment(ctx context.Context, commentID string) error {
	_, pageToken, err := c.ResolvePage(ctx)
	if err != nil {
		return err
	}
	_, err = c.doWith(ctx, pageToken, http.MethodPost, commentID+"/likes", url.Values{})

	return err
}

// React likes a post as the Page. Facebook's API only exposes Like for Pages;
// the other reaction types need a user token, so they are refused here.
func (c *Client) React(ctx context.Context, postID string, reaction social.Reaction) error {
	if reaction != social.ReactionLike {
		return &social.ProviderError{Message: "Facebook only supports Like for Pages through the API", Transient: false}
	}
	_, pageToken, err := c.ResolvePage(ctx)
	if err != nil {
		return err
	}
	_, err = c.doWith(ctx, pageToken, http.MethodPost, postID+"/likes", url.Values{})

	return err
}

// Unreact removes the Page's like from a post.
func (c *Client) Unreact(ctx context.Context, postID string, reaction social.Reaction) error {
	if reaction != social.ReactionLike {
		return &social.ProviderError{Message: "Facebook only supports Like for Pages through the API", Transient: false}
	}
	_, pageToken, err := c.ResolvePage(ctx)
	if err != nil {
		return err
	}
	_, err = c.doWith(ctx, pageToken, http.MethodDelete, postID+"/likes", url.Values{})

	return err
}

// Share shares a post to the Page's own feed with an optional message.
func (c *Client) Share(ctx context.Context, postID, message string) (*social.PostResult, error) {
	pageID, pageToken, err := c.ResolvePage(ctx)
	if err != nil {
		return nil, err
	}
	meta, err := c.doWith(ctx, pageToken, http.MethodGet, postID, url.Values{"fields": {"permalink_url"}})
	if err != nil {
		return nil, err
	}
	permalink := stringValue(meta["permalink_url"])
	if permalink == "" {
		return nil, &social.ProviderError{Message: "this post has no public permalink to share", Transient: false}
	}

	form := url.Values{"link": {permalink}}
	if message != "" {
		form.Set("message", message)
	}
	out, err := c.doWith(ctx, pageToken, http.MethodPost, pageID+"/feed", form)
	if err != nil {
		return nil, err
	}
	id := stringValue(out["id"])
	if id == "" {
		return nil, &social.ProviderError{Message: "Facebook did not return a share id", Transient: true}
	}

	return &social.PostResult{ID: id, Permalink: permalink}, nil
}

func intValue(v any) int {
	switch value := v.(type) {
	case float64:
		return int(value)
	case int:
		return value
	case json.Number:
		n, _ := value.Int64()

		return int(n)
	default:
		return 0
	}
}

func summaryCount(v any, key string) int {
	entry, ok := v.(map[string]any)
	if !ok {
		return 0
	}
	if key == "count" {
		return intValue(entry["count"])
	}
	if summary, ok := entry["summary"].(map[string]any); ok {
		return intValue(summary["total_count"])
	}

	return 0
}

func timeValue(v any) time.Time {
	raw := stringValue(v)
	if raw == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}
	}

	return parsed.UTC()
}

func stringValue(v any) string {
	s, _ := v.(string)

	return s
}

func nestedString(v any, path ...string) string {
	cur := v
	for _, key := range path {
		entry, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = entry[key]
	}

	return stringValue(cur)
}

func firstOf(values []string) string {
	if len(values) == 0 {
		return ""
	}

	return values[0]
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}

	return ""
}

// feedPhotos collects the image URLs from a post's attachments.
func feedPhotos(entry map[string]any) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(url string) {
		if url == "" || seen[url] {
			return
		}
		seen[url] = true
		out = append(out, url)
	}

	attachments, _ := entry["attachments"].(map[string]any)
	data, _ := attachments["data"].([]any)
	for _, item := range data {
		attachment, ok := item.(map[string]any)
		if !ok {
			continue
		}
		add(nestedString(attachment["media"], "image", "src"))

		subs, _ := attachment["subattachments"].(map[string]any)
		subData, _ := subs["data"].([]any)
		for _, sub := range subData {
			subAttachment, ok := sub.(map[string]any)
			if !ok {
				continue
			}
			add(nestedString(subAttachment["media"], "image", "src"))
		}
	}

	return out
}
