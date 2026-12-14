// Package social owns per-user social publishing: a connection to a Page and
// the queue of posts that are sent to it.
package social

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// ProviderFacebook is the only provider today; the column keeps room for others.
const ProviderFacebook = "facebook"

// Connection states.
const (
	StatusConnected    = "connected"
	StatusError        = "error"
	StatusDisconnected = "disconnected"
)

// PostStatus is the lifecycle of a queued post.
type PostStatus string

const (
	PostDraft     PostStatus = "draft"
	PostScheduled PostStatus = "scheduled"
	PostPosting   PostStatus = "posting"
	PostPosted    PostStatus = "posted"
	PostFailed    PostStatus = "failed"
	PostCanceled  PostStatus = "canceled"
	PostDeleted   PostStatus = "deleted"
)

// Errors returned to the HTTP layer.
var (
	ErrConnectionNotFound = errors.New("social connection not found")
	ErrPostNotFound       = errors.New("social post not found")
	ErrNotConnected       = errors.New("facebook is not connected for this account")
	ErrPostLocked         = errors.New("this post can no longer be edited")
	ErrEmptyBody          = errors.New("post body is required")
)

// PageInfo is what the provider reports for the connected Page.
type PageInfo struct {
	ID   string
	Name string
	Link string
}

// PostInput is one publish request.
type PostInput struct {
	Message  string
	Link     string
	ImageURL string
	MediaID  string
}

// PostResult is the provider's answer.
type PostResult struct {
	ID        string
	Permalink string
}

// PageOverview is the Page's public counters.
type PageOverview struct {
	ID                string
	Name              string
	Link              string
	About             string
	ProfilePictureURL string
	CoverPictureURL   string
	FollowersCount    int
	LikesCount        int
	PostCount         int
}

// FeedPost is one post on the Page, including posts created outside Vyzorix.
type FeedPost struct {
	CreatedAt    time.Time
	ID           string
	Message      string
	PermalinkURL string
	Picture      string
	MyReaction   string
	Photos       []string
	Shares       int
	Likes        int
	Comments     int
}

// Story is one active Page story.
type Story struct {
	CreatedAt    time.Time
	ExpiresAt    time.Time
	ID           string
	MediaType    string
	MediaURL     string
	PermalinkURL string
	Caption      string
}

// Comment is one comment on a post.
type Comment struct {
	CreatedAt    time.Time
	ID           string
	PostID       string
	Message      string
	Author       string
	PermalinkURL string
	LikeCount    int
}

// Reaction is a Facebook reaction type.
type Reaction string

const (
	ReactionLike  Reaction = "LIKE"
	ReactionLove  Reaction = "LOVE"
	ReactionWow   Reaction = "WOW"
	ReactionHaha  Reaction = "HAHA"
	ReactionSad   Reaction = "SAD"
	ReactionAngry Reaction = "ANGRY"
)

// Valid reports whether the reaction is one Facebook accepts.
func (r Reaction) Valid() bool {
	switch r {
	case ReactionLike, ReactionLove, ReactionWow, ReactionHaha, ReactionSad, ReactionAngry:
		return true
	default:
		return false
	}
}

// ValidationError marks a request the caller can fix.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// Invalid wraps a caller-fixable problem.
func Invalid(message string) error { return &ValidationError{Message: message} }

// ProviderError is a Graph API failure. Transient says whether retrying can help.
type ProviderError struct {
	Message   string
	TraceID   string
	Code      int
	Subcode   int
	Transient bool
}

func (e *ProviderError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message == "" {
		return "provider request failed"
	}

	return e.Message
}

// Client is the provider surface the service needs. Implemented by
// infrastructure/facebook so the application layer stays provider-agnostic.
type Client interface {
	Verify(ctx context.Context) (*PageInfo, error)
	// ResolvePage returns the Page id and token used for publishing. A system
	// user token must be exchanged for the Page token, and the publishable id can
	// differ from the global Page id the caller supplied.
	ResolvePage(ctx context.Context) (id, token string, err error)
	CreatePost(ctx context.Context, in PostInput) (*PostResult, error)
	// UploadPhoto stores an image as an unpublished Page photo and returns its id.
	UploadPhoto(ctx context.Context, filename, contentType string, data []byte) (string, error)
	// UpdatePost changes the message of a published post.
	UpdatePost(ctx context.Context, facebookPostID, message string) error
	// DeletePost removes a published post from the Page.
	DeletePost(ctx context.Context, facebookPostID string) error
	// Overview reads the Page's public counters.
	Overview(ctx context.Context) (*PageOverview, error)
	// Feed lists the Page's posts, newest first. after is the paging cursor.
	Feed(ctx context.Context, limit int, after string) ([]FeedPost, string, error)
	// Stories lists the Page's active stories.
	Stories(ctx context.Context) ([]Story, error)
	// CreateStory publishes an uploaded Page photo as a story.
	CreateStory(ctx context.Context, mediaID, caption string) (*PostResult, error)
	// Comments lists a post's comments.
	Comments(ctx context.Context, postID string, limit int) ([]Comment, error)
	CreateComment(ctx context.Context, postID, message string) (*Comment, error)
	DeleteComment(ctx context.Context, commentID string) error
	LikeComment(ctx context.Context, commentID string) error
	React(ctx context.Context, postID string, reaction Reaction) error
	Unreact(ctx context.Context, postID string, reaction Reaction) error
	Share(ctx context.Context, postID, message string) (*PostResult, error)
}

// Connection is the user's link to a Page. Secret fields hold ciphertext.
type Connection struct {
	LastCheckedAt *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
	ID            string
	UserID        string
	OrgID         string
	Provider      string
	AppID         string
	AppSecretEnc  string
	PageID        string
	PageName      string
	PageLink      string
	TokenEnc      string
	Status        string
	LastError     string
	ConnectedBy   string
}

// Connected reports whether the connection can publish.
func (c *Connection) Connected() bool {
	return c != nil && c.Status == StatusConnected && c.TokenEnc != "" && c.PageID != ""
}

// Post is one queued or published message.
type Post struct {
	CreatedAt      time.Time
	UpdatedAt      time.Time
	ScheduledAt    *time.Time
	PostedAt       *time.Time
	ImageURL       string
	UserID         string
	OrgID          string
	Body           string
	LinkURL        string
	ID             string
	MediaID        string
	MyReaction     string
	Status         PostStatus
	FacebookPostID string
	PermalinkURL   string
	LastError      string
	CreatedBy      string
	Attempts       int
}

// Editable reports whether the content can still change.
func (p *Post) Editable() bool {
	switch p.Status {
	case PostDraft, PostScheduled, PostFailed:
		return true
	default:
		return false
	}
}

// Validate checks the content limits before it is stored.
func (p *Post) Validate() error {
	body := strings.TrimSpace(p.Body)
	if body == "" {
		return ErrEmptyBody
	}
	if utf8.RuneCountInString(body) > 5000 {
		return errors.New("post body is limited to 5000 characters")
	}
	if p.LinkURL != "" && !strings.HasPrefix(p.LinkURL, "https://") {
		return fmt.Errorf("link_url must be https")
	}
	if p.ImageURL != "" && !strings.HasPrefix(p.ImageURL, "https://") {
		return fmt.Errorf("image_url must be https")
	}

	return nil
}

// DuePost is a post plus the connection needed to publish it.
type DuePost struct {
	Connection Connection
	Post       Post
}

// Repository is the per-user persistence contract.
type Repository interface {
	GetConnection(ctx context.Context, userID string) (*Connection, error)
	SaveConnection(ctx context.Context, connection *Connection) error
	DeleteConnection(ctx context.Context, userID string) error

	ListPosts(ctx context.Context, userID string, limit int) ([]Post, error)
	GetPost(ctx context.Context, userID, id string) (*Post, error)
	CreatePost(ctx context.Context, post *Post) error
	UpdatePost(ctx context.Context, post *Post) error
	DeletePost(ctx context.Context, userID, id string) error

	SetReaction(ctx context.Context, userID, postID, reaction string) error
	ClearReaction(ctx context.Context, userID, postID string) error
	ReactionsForPosts(ctx context.Context, userID string, postIDs []string) (map[string]string, error)

	DuePosts(ctx context.Context, now time.Time, limit int) ([]DuePost, error)
	ClaimPost(ctx context.Context, id string, now time.Time) (bool, error)
	MarkPosted(ctx context.Context, id, facebookPostID, permalink string, at time.Time) error
	MarkFailed(ctx context.Context, id, message string, retryAt time.Time, terminal bool) error
}
