// Package social implements per-user social publishing.
package social

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	domain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/social"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/crypto"
)

const maxAttempts = 5

var retryBackoff = []time.Duration{
	1 * time.Minute,
	5 * time.Minute,
	15 * time.Minute,
	1 * time.Hour,
	6 * time.Hour,
}

// ConnectionInput is a connect or update request.
type ConnectionInput struct {
	AppID       string
	AppSecret   string
	PageID      string
	AccessToken string
}

// NewPost is a create request. ScheduledAt is epoch milliseconds; nil or 0
// keeps the post as a draft.
type NewPost struct {
	ScheduledAt *int64
	Body        string
	LinkURL     string
	ImageURL    string
	MediaID     string
}

// PostPatch edits a post. Nil fields are unchanged; a pointer to "" clears a
// link, image or media id, and ScheduledAt 0 returns the post to draft.
type PostPatch struct {
	Body        *string
	LinkURL     *string
	ImageURL    *string
	MediaID     *string
	ScheduledAt *int64
}

// TestResult is the outcome of a live connection check.
type TestResult struct {
	CheckedAt time.Time
	PageID    string
	PageName  string
	Error     string
	OK        bool
}

// Service owns connections, the post queue and publishing.
type Service struct {
	repo      domain.Repository
	newClient func(token, pageID string) domain.Client
	log       *slog.Logger
	now       func() time.Time
	key       string
}

// NewService wires the service. key encrypts the stored token and app secret;
// it must be stable, because rotating it makes stored connections unreadable.
func NewService(repo domain.Repository, key string, newClient func(token, pageID string) domain.Client, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}

	return &Service{
		repo:      repo,
		newClient: newClient,
		log:       log,
		key:       key,
		now:       time.Now,
	}
}

// WithClock overrides the clock in tests.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now

	return s
}

func (s *Service) encrypt(value string) (string, error) {
	if s.key == "" {
		return "", errors.New("integration encryption key is not configured")
	}
	ciphertext, err := crypto.EncryptAES256GCM(s.key, []byte(value))
	if err != nil {
		return "", err
	}

	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

func (s *Service) decrypt(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return "", err
	}
	plaintext, err := crypto.DecryptAES256GCM(s.key, raw)
	if err != nil {
		return "", err
	}

	return string(plaintext), nil
}

// Connection returns the user's connection, or nil when none exists.
func (s *Service) Connection(ctx context.Context, userID string) (*domain.Connection, error) {
	return s.repo.GetConnection(ctx, userID)
}

// Connect validates the credentials against the provider and stores them
// encrypted. Empty secret/token fields keep the stored value on update.
func (s *Service) Connect(ctx context.Context, userID string, in ConnectionInput) (*domain.Connection, error) {
	existing, err := s.repo.GetConnection(ctx, userID)
	if err != nil {
		return nil, err
	}

	appID := strings.TrimSpace(in.AppID)
	if appID == "" && existing != nil {
		appID = existing.AppID
	}
	pageID := strings.TrimSpace(in.PageID)
	if pageID == "" && existing != nil {
		pageID = existing.PageID
	}
	token := strings.TrimSpace(in.AccessToken)
	if token == "" && existing != nil {
		if token, err = s.decrypt(existing.TokenEnc); err != nil {
			return nil, domain.Invalid("the stored token could not be read; paste it again")
		}
	}
	if pageID == "" {
		return nil, domain.Invalid("page_id is required")
	}
	if token == "" {
		return nil, domain.Invalid("access_token is required")
	}

	secretEnc := ""
	switch {
	case strings.TrimSpace(in.AppSecret) != "":
		if secretEnc, err = s.encrypt(strings.TrimSpace(in.AppSecret)); err != nil {
			return nil, err
		}
	case existing != nil:
		secretEnc = existing.AppSecretEnc
	}

	client := s.newClient(token, pageID)
	info, err := client.Verify(ctx)
	if err != nil {
		return nil, err
	}
	publishID, _, err := client.ResolvePage(ctx)
	if err != nil {
		return nil, err
	}
	tokenEnc, err := s.encrypt(token)
	if err != nil {
		return nil, err
	}

	now := s.now().UTC()
	conn := &domain.Connection{
		ID:            uuid.NewString(),
		UserID:        userID,
		OrgID:         "",
		Provider:      domain.ProviderFacebook,
		AppID:         appID,
		AppSecretEnc:  secretEnc,
		PageID:        publishID,
		PageName:      info.Name,
		PageLink:      info.Link,
		TokenEnc:      tokenEnc,
		Status:        domain.StatusConnected,
		ConnectedBy:   userID,
		CreatedAt:     now,
		UpdatedAt:     now,
		LastCheckedAt: &now,
	}
	if existing != nil {
		conn.ID = existing.ID
		conn.CreatedAt = existing.CreatedAt
	}
	if err := s.repo.SaveConnection(ctx, conn); err != nil {
		return nil, err
	}

	return conn, nil
}

// Disconnect removes the connection and queued posts. Published posts stay.
func (s *Service) Disconnect(ctx context.Context, userID string) error {
	return s.repo.DeleteConnection(ctx, userID)
}

// Test checks the stored token against the provider and records the result.
func (s *Service) Test(ctx context.Context, userID string) (*TestResult, error) {
	conn, err := s.repo.GetConnection(ctx, userID)
	if err != nil {
		return nil, err
	}
	if conn == nil {
		return nil, domain.ErrConnectionNotFound
	}
	token, err := s.decrypt(conn.TokenEnc)
	if err != nil {
		return nil, domain.Invalid("the stored token could not be read; paste it again")
	}

	now := s.now().UTC()
	result := &TestResult{CheckedAt: now}
	client := s.newClient(token, conn.PageID)
	info, verifyErr := client.Verify(ctx)
	if verifyErr != nil {
		result.Error = verifyErr.Error()
		conn.Status = domain.StatusError
		conn.LastError = result.Error
	} else if publishID, _, resolveErr := client.ResolvePage(ctx); resolveErr != nil {
		result.Error = resolveErr.Error()
		conn.Status = domain.StatusError
		conn.LastError = result.Error
	} else {
		result.OK = true
		result.PageID = publishID
		result.PageName = info.Name
		conn.Status = domain.StatusConnected
		conn.LastError = ""
		conn.PageID = publishID
		conn.PageName = info.Name
		conn.PageLink = info.Link
	}
	conn.LastCheckedAt = &now
	conn.UpdatedAt = now
	if err := s.repo.SaveConnection(ctx, conn); err != nil {
		return nil, err
	}

	return result, nil
}

// ListPosts returns the user's queue, newest first.
func (s *Service) ListPosts(ctx context.Context, userID string, limit int) ([]domain.Post, error) {
	return s.repo.ListPosts(ctx, userID, limit)
}

// CreatePost validates and stores a draft or scheduled post.
func (s *Service) CreatePost(ctx context.Context, userID string, in NewPost) (*domain.Post, error) {
	now := s.now().UTC()
	post := &domain.Post{
		ID:        uuid.NewString(),
		UserID:    userID,
		OrgID:     "",
		Body:      strings.TrimSpace(in.Body),
		LinkURL:   strings.TrimSpace(in.LinkURL),
		ImageURL:  strings.TrimSpace(in.ImageURL),
		MediaID:   strings.TrimSpace(in.MediaID),
		Status:    domain.PostDraft,
		CreatedBy: userID,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if in.ScheduledAt != nil && *in.ScheduledAt > 0 {
		at := time.UnixMilli(*in.ScheduledAt).UTC()
		if at.Before(now) {
			at = now
		}
		post.ScheduledAt = &at
		post.Status = domain.PostScheduled
	}
	if err := post.Validate(); err != nil {
		return nil, domain.Invalid(err.Error())
	}
	if err := s.repo.CreatePost(ctx, post); err != nil {
		return nil, err
	}

	return post, nil
}

// UpdatePost edits a post. Unpublished posts accept every field; a published
// post accepts only its message, which is updated on Facebook too.
func (s *Service) UpdatePost(ctx context.Context, userID, id string, patch PostPatch) (*domain.Post, error) {
	post, err := s.repo.GetPost(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if post.Status == domain.PostPosted {
		return s.updatePublished(ctx, userID, post, patch)
	}
	if !post.Editable() {
		return nil, domain.ErrPostLocked
	}
	if patch.Body != nil {
		post.Body = strings.TrimSpace(*patch.Body)
	}
	if patch.LinkURL != nil {
		post.LinkURL = strings.TrimSpace(*patch.LinkURL)
	}
	if patch.ImageURL != nil {
		post.ImageURL = strings.TrimSpace(*patch.ImageURL)
	}
	if patch.MediaID != nil {
		post.MediaID = strings.TrimSpace(*patch.MediaID)
	}
	if patch.ScheduledAt != nil {
		if *patch.ScheduledAt <= 0 {
			post.ScheduledAt = nil
			post.Status = domain.PostDraft
		} else {
			at := time.UnixMilli(*patch.ScheduledAt).UTC()
			now := s.now().UTC()
			if at.Before(now) {
				at = now
			}
			post.ScheduledAt = &at
			post.Status = domain.PostScheduled
		}
	}
	if err = post.Validate(); err != nil {
		return nil, domain.Invalid(err.Error())
	}
	post.UpdatedAt = s.now().UTC()
	if err = s.repo.UpdatePost(ctx, post); err != nil {
		return nil, err
	}

	return post, nil
}

func (s *Service) updatePublished(ctx context.Context, userID string, post *domain.Post, patch PostPatch) (*domain.Post, error) {
	if patch.Body == nil {
		return nil, domain.Invalid("published posts can only change the message")
	}
	if patch.LinkURL != nil || patch.ImageURL != nil || patch.MediaID != nil || patch.ScheduledAt != nil {
		return nil, domain.Invalid("only the message can change after publishing")
	}
	body := strings.TrimSpace(*patch.Body)
	if body == "" {
		return nil, domain.Invalid("post body is required")
	}
	if len([]rune(body)) > 5000 {
		return nil, domain.Invalid("post body is limited to 5000 characters")
	}

	conn, err := s.repo.GetConnection(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !conn.Connected() {
		return nil, domain.ErrNotConnected
	}
	token, err := s.decrypt(conn.TokenEnc)
	if err != nil {
		return nil, domain.Invalid("the stored token could not be read; paste it again")
	}
	if err := s.newClient(token, conn.PageID).UpdatePost(ctx, post.FacebookPostID, body); err != nil {
		return nil, err
	}
	post.Body = body
	post.UpdatedAt = s.now().UTC()
	if err := s.repo.UpdatePost(ctx, post); err != nil {
		return nil, err
	}

	return post, nil
}

// connectedClient resolves the user's connection to a ready provider client and
// returns the connection so callers can use the Page identity.
func (s *Service) connectedClient(ctx context.Context, userID string) (domain.Client, *domain.Connection, error) {
	conn, err := s.repo.GetConnection(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	if !conn.Connected() {
		return nil, nil, domain.ErrNotConnected
	}
	token, err := s.decrypt(conn.TokenEnc)
	if err != nil {
		return nil, nil, domain.Invalid("the stored token could not be read; paste it again")
	}

	return s.newClient(token, conn.PageID), conn, nil
}

// Overview reads the Page's public counters.
func (s *Service) Overview(ctx context.Context, userID string) (*domain.PageOverview, error) {
	client, _, err := s.connectedClient(ctx, userID)
	if err != nil {
		return nil, err
	}

	return client.Overview(ctx)
}

// Feed lists the Page's posts, including posts created outside Vyzorix.
func (s *Service) Feed(ctx context.Context, userID string, limit int, after string) ([]domain.FeedPost, string, error) {
	client, _, err := s.connectedClient(ctx, userID)
	if err != nil {
		return nil, "", err
	}

	posts, next, err := client.Feed(ctx, limit, after)
	if err != nil {
		return nil, "", err
	}
	ids := make([]string, 0, len(posts))
	for _, post := range posts {
		if post.ID != "" {
			ids = append(ids, post.ID)
		}
	}
	if reactions, reactionErr := s.repo.ReactionsForPosts(ctx, userID, ids); reactionErr == nil {
		for i := range posts {
			posts[i].MyReaction = reactions[posts[i].ID]
		}
	}

	return posts, next, nil
}

// Stories lists the Page's active stories.
func (s *Service) Stories(ctx context.Context, userID string) ([]domain.Story, error) {
	client, _, err := s.connectedClient(ctx, userID)
	if err != nil {
		return nil, err
	}

	return client.Stories(ctx)
}

// CreateStory publishes an uploaded Page photo as a story.
func (s *Service) CreateStory(ctx context.Context, userID, mediaID, caption string) (*domain.PostResult, error) {
	client, _, err := s.connectedClient(ctx, userID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(mediaID) == "" {
		return nil, domain.Invalid("media_id is required")
	}

	return client.CreateStory(ctx, strings.TrimSpace(mediaID), strings.TrimSpace(caption))
}

// Comments lists a post's comments.
func (s *Service) Comments(ctx context.Context, userID, postID string, limit int) ([]domain.Comment, error) {
	if strings.TrimSpace(postID) == "" {
		return nil, domain.Invalid("post id is required")
	}
	client, _, err := s.connectedClient(ctx, userID)
	if err != nil {
		return nil, err
	}

	return client.Comments(ctx, postID, limit)
}

// CreateComment posts a comment as the Page.
func (s *Service) CreateComment(ctx context.Context, userID, postID, message string) (*domain.Comment, error) {
	if strings.TrimSpace(postID) == "" {
		return nil, domain.Invalid("post id is required")
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return nil, domain.Invalid("comment message is required")
	}
	if len([]rune(message)) > 8000 {
		return nil, domain.Invalid("comment is limited to 8000 characters")
	}
	client, conn, err := s.connectedClient(ctx, userID)
	if err != nil {
		return nil, err
	}
	comment, err := client.CreateComment(ctx, postID, message)
	if err != nil {
		return nil, err
	}
	if comment != nil && comment.Author == "" {
		comment.Author = conn.PageName
	}

	return comment, nil
}

// DeleteComment removes a comment.
func (s *Service) DeleteComment(ctx context.Context, userID, commentID string) error {
	if strings.TrimSpace(commentID) == "" {
		return domain.Invalid("comment id is required")
	}
	client, _, err := s.connectedClient(ctx, userID)
	if err != nil {
		return err
	}

	return client.DeleteComment(ctx, commentID)
}

// LikeComment likes a comment as the Page.
func (s *Service) LikeComment(ctx context.Context, userID, commentID string) error {
	if strings.TrimSpace(commentID) == "" {
		return domain.Invalid("comment id is required")
	}
	client, _, err := s.connectedClient(ctx, userID)
	if err != nil {
		return err
	}

	return client.LikeComment(ctx, commentID)
}

// React adds a reaction to a post as the Page.
func (s *Service) React(ctx context.Context, userID, postID string, reaction domain.Reaction) error {
	if strings.TrimSpace(postID) == "" {
		return domain.Invalid("post id is required")
	}
	if !reaction.Valid() {
		return domain.Invalid("unsupported reaction")
	}
	client, _, err := s.connectedClient(ctx, userID)
	if err != nil {
		return err
	}

	if err := client.React(ctx, postID, reaction); err != nil {
		return err
	}
	_ = s.repo.SetReaction(ctx, userID, postID, string(reaction))

	return nil
}

// Unreact removes the Page's reaction from a post.
func (s *Service) Unreact(ctx context.Context, userID, postID string, reaction domain.Reaction) error {
	if strings.TrimSpace(postID) == "" {
		return domain.Invalid("post id is required")
	}
	if !reaction.Valid() {
		return domain.Invalid("unsupported reaction")
	}
	client, _, err := s.connectedClient(ctx, userID)
	if err != nil {
		return err
	}
	if err := client.Unreact(ctx, postID, reaction); err != nil {
		return err
	}
	_ = s.repo.ClearReaction(ctx, userID, postID)

	return nil
}

// Share shares a post to the Page's feed.
func (s *Service) Share(ctx context.Context, userID, postID, message string) (*domain.PostResult, error) {
	if strings.TrimSpace(postID) == "" {
		return nil, domain.Invalid("post id is required")
	}
	client, _, err := s.connectedClient(ctx, userID)
	if err != nil {
		return nil, err
	}

	return client.Share(ctx, postID, strings.TrimSpace(message))
}

// UpdateExternalPost edits a post that was created outside Vyzorix.
func (s *Service) UpdateExternalPost(ctx context.Context, userID, postID, message string) error {
	if strings.TrimSpace(postID) == "" {
		return domain.Invalid("post id is required")
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return domain.Invalid("post body is required")
	}
	if len([]rune(message)) > 5000 {
		return domain.Invalid("post body is limited to 5000 characters")
	}
	client, _, err := s.connectedClient(ctx, userID)
	if err != nil {
		return err
	}

	return client.UpdatePost(ctx, postID, message)
}

// DeleteExternalPost removes a post that was created outside Vyzorix.
func (s *Service) DeleteExternalPost(ctx context.Context, userID, postID string) error {
	if strings.TrimSpace(postID) == "" {
		return domain.Invalid("post id is required")
	}
	client, _, err := s.connectedClient(ctx, userID)
	if err != nil {
		return err
	}

	return client.DeletePost(ctx, postID)
}

// UploadMedia stores an image as an unpublished Page photo and returns its id.
func (s *Service) UploadMedia(ctx context.Context, userID, filename, contentType string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", domain.Invalid("file is empty")
	}
	if contentType != "" && !strings.HasPrefix(contentType, "image/") {
		return "", domain.Invalid("only image uploads are supported")
	}
	conn, err := s.repo.GetConnection(ctx, userID)
	if err != nil {
		return "", err
	}
	if !conn.Connected() {
		return "", domain.ErrNotConnected
	}
	token, err := s.decrypt(conn.TokenEnc)
	if err != nil {
		return "", domain.Invalid("the stored token could not be read; paste it again")
	}

	return s.newClient(token, conn.PageID).UploadPhoto(ctx, filename, contentType, data)
}

// DeletePost removes a post. A published post is deleted from Facebook first,
// then marked deleted here; an unpublished post is removed from the queue.
func (s *Service) DeletePost(ctx context.Context, userID, id string) error {
	post, err := s.repo.GetPost(ctx, userID, id)
	if err != nil {
		return err
	}
	if post.Status == domain.PostDeleted {
		return nil
	}
	if post.Status == domain.PostPosted {
		conn, err := s.repo.GetConnection(ctx, userID)
		if err != nil {
			return err
		}
		if !conn.Connected() {
			return domain.ErrNotConnected
		}
		token, err := s.decrypt(conn.TokenEnc)
		if err != nil {
			return domain.Invalid("the stored token could not be read; paste it again")
		}
		if err := s.newClient(token, conn.PageID).DeletePost(ctx, post.FacebookPostID); err != nil {
			return err
		}
		post.Status = domain.PostDeleted
		post.UpdatedAt = s.now().UTC()

		return s.repo.UpdatePost(ctx, post)
	}
	if post.Status == domain.PostPosting {
		return domain.ErrPostLocked
	}

	return s.repo.DeletePost(ctx, userID, id)
}

// PostNow publishes immediately and returns the resulting post.
func (s *Service) PostNow(ctx context.Context, userID, id string) (*domain.Post, error) {
	post, err := s.repo.GetPost(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if !post.Editable() {
		return nil, domain.ErrPostLocked
	}
	conn, err := s.repo.GetConnection(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !conn.Connected() {
		return nil, domain.ErrNotConnected
	}

	now := s.now().UTC()
	post.ScheduledAt = &now
	post.Status = domain.PostScheduled
	post.UpdatedAt = now
	if err = s.repo.UpdatePost(ctx, post); err != nil {
		return nil, err
	}

	claimed, err := s.repo.ClaimPost(ctx, post.ID, now)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, domain.Invalid("this post is already being published")
	}
	if err := s.publish(ctx, post, *conn); err != nil {
		return post, err
	}

	return post, nil
}

// RunDue publishes every post whose time has come. It is safe to run on more
// than one instance: ClaimPost decides which worker owns a post.
func (s *Service) RunDue(ctx context.Context) (int, error) {
	due, err := s.repo.DuePosts(ctx, s.now().UTC(), 20)
	if err != nil {
		return 0, err
	}

	published := 0
	for _, item := range due {
		post := item.Post
		claimed, err := s.repo.ClaimPost(ctx, post.ID, s.now().UTC())
		if err != nil {
			s.log.Error("social: claim post", "post_id", post.ID, "error", err)
			continue
		}
		if !claimed {
			continue
		}
		if err := s.publish(ctx, &post, item.Connection); err != nil {
			s.log.Warn("social: publish failed", "post_id", post.ID, "error", err)
			continue
		}
		published++
	}

	return published, nil
}

func (s *Service) publish(ctx context.Context, post *domain.Post, conn domain.Connection) error {
	token, err := s.decrypt(conn.TokenEnc)
	if err != nil {
		_ = s.repo.MarkFailed(ctx, post.ID, "the stored token could not be read", time.Time{}, true)

		return err
	}

	result, err := s.newClient(token, conn.PageID).CreatePost(ctx, domain.PostInput{
		Message:  post.Body,
		Link:     post.LinkURL,
		ImageURL: post.ImageURL,
	})
	if err != nil {
		attempts := post.Attempts + 1
		var providerErr *domain.ProviderError
		transient := errors.As(err, &providerErr) && providerErr.Transient
		terminal := !transient || attempts >= maxAttempts
		retryAt := s.now().UTC().Add(backoffFor(attempts))
		if terminal {
			retryAt = time.Time{}
		}
		_ = s.repo.MarkFailed(ctx, post.ID, err.Error(), retryAt, terminal)
		post.Status = domain.PostFailed
		post.Attempts = attempts
		post.LastError = err.Error()

		return err
	}

	now := s.now().UTC()
	if err := s.repo.MarkPosted(ctx, post.ID, result.ID, result.Permalink, now); err != nil {
		return err
	}
	post.Status = domain.PostPosted
	post.FacebookPostID = result.ID
	post.PermalinkURL = result.Permalink
	post.PostedAt = &now
	post.LastError = ""

	return nil
}

func backoffFor(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if attempt > len(retryBackoff) {
		attempt = len(retryBackoff)
	}

	return retryBackoff[attempt-1]
}
