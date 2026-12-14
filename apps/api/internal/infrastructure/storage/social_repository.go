package storage

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/social"
)

// SocialRepository persists per-user social connections and posts.
type SocialRepository struct {
	db *sql.DB
}

// NewSocialRepository creates a SocialRepository.
func NewSocialRepository(db *sql.DB) *SocialRepository {
	return &SocialRepository{db: db}
}

const connectionColumns = `id, user_id, org_id, provider, app_id, app_secret_enc, page_id, page_name, page_link,
	access_token_enc, status, last_error, last_checked_at, connected_by, created_at, updated_at`

func scanConnection(scanner interface{ Scan(...any) error }) (*social.Connection, error) {
	var c social.Connection
	var lastChecked int64
	var createdAt, updatedAt int64
	err := scanner.Scan(
		&c.ID, &c.UserID, &c.OrgID, &c.Provider, &c.AppID, &c.AppSecretEnc, &c.PageID, &c.PageName, &c.PageLink,
		&c.TokenEnc, &c.Status, &c.LastError, &lastChecked, &c.ConnectedBy, &createdAt, &updatedAt,
	)
	if err != nil {
		return nil, err
	}
	c.CreatedAt = time.UnixMilli(createdAt)
	c.UpdatedAt = time.UnixMilli(updatedAt)
	if lastChecked > 0 {
		t := time.UnixMilli(lastChecked)
		c.LastCheckedAt = &t
	}

	return &c, nil
}

// GetConnection returns the user's connection, or nil when none exists.
func (r *SocialRepository) GetConnection(ctx context.Context, userID string) (*social.Connection, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+connectionColumns+` FROM social_connections WHERE user_id = ? AND provider = ?`,
		userID, social.ProviderFacebook)
	c, err := scanConnection(row)
	if errors.Is(err, sql.ErrNoRows) {
		// No connection is a normal state: the console shows "not
		// connected" and Connect creates the first one.
		return nil, nil //nolint:nilnil
	}
	if err != nil {
		return nil, err
	}

	return c, nil
}

// SaveConnection upserts the connection for its org and provider.
func (r *SocialRepository) SaveConnection(ctx context.Context, c *social.Connection) error {
	var lastChecked int64
	if c.LastCheckedAt != nil {
		lastChecked = c.LastCheckedAt.UnixMilli()
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO social_connections (`+connectionColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id, provider) DO UPDATE SET
			app_id = excluded.app_id,
			app_secret_enc = excluded.app_secret_enc,
			page_id = excluded.page_id,
			page_name = excluded.page_name,
			page_link = excluded.page_link,
			access_token_enc = excluded.access_token_enc,
			status = excluded.status,
			last_error = excluded.last_error,
			last_checked_at = excluded.last_checked_at,
			connected_by = excluded.connected_by,
			updated_at = excluded.updated_at`,
		c.ID, c.UserID, c.OrgID, c.Provider, c.AppID, c.AppSecretEnc, c.PageID, c.PageName, c.PageLink,
		c.TokenEnc, c.Status, c.LastError, lastChecked, c.ConnectedBy,
		c.CreatedAt.UnixMilli(), c.UpdatedAt.UnixMilli(),
	)

	return err
}

// DeleteConnection removes the user's connection and any queued posts.
func (r *SocialRepository) DeleteConnection(ctx context.Context, userID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM social_connections WHERE user_id = ? AND provider = ?`, userID, social.ProviderFacebook); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM social_posts WHERE user_id = ? AND status IN (?, ?, ?)`,
		userID, social.PostDraft, social.PostScheduled, social.PostFailed); err != nil {
		return err
	}

	return tx.Commit()
}

const postColumns = `id, user_id, org_id, body, link_url, image_url, media_id, status, scheduled_at, attempts,
	facebook_post_id, permalink_url, last_error, created_by, created_at, updated_at, posted_at`

func scanPost(scanner interface{ Scan(...any) error }) (*social.Post, error) {
	var p social.Post
	var status string
	var scheduledAt, createdAt, updatedAt, postedAt int64
	err := scanner.Scan(
		&p.ID, &p.UserID, &p.OrgID, &p.Body, &p.LinkURL, &p.ImageURL, &p.MediaID, &status, &scheduledAt, &p.Attempts,
		&p.FacebookPostID, &p.PermalinkURL, &p.LastError, &p.CreatedBy,
		&createdAt, &updatedAt, &postedAt,
	)
	if err != nil {
		return nil, err
	}
	p.Status = social.PostStatus(status)
	p.CreatedAt = time.UnixMilli(createdAt)
	p.UpdatedAt = time.UnixMilli(updatedAt)
	if scheduledAt > 0 {
		t := time.UnixMilli(scheduledAt)
		p.ScheduledAt = &t
	}
	if postedAt > 0 {
		t := time.UnixMilli(postedAt)
		p.PostedAt = &t
	}

	return &p, nil
}

// ListPosts returns the user's posts, newest first.
func (r *SocialRepository) ListPosts(ctx context.Context, userID string, limit int) ([]social.Post, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+postColumns+` FROM social_posts WHERE user_id = ? ORDER BY created_at DESC LIMIT ?`,
		userID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	posts := make([]social.Post, 0, limit)
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, err
		}
		posts = append(posts, *p)
	}

	return posts, rows.Err()
}

// GetPost returns one per-user post.
func (r *SocialRepository) GetPost(ctx context.Context, userID, id string) (*social.Post, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+postColumns+` FROM social_posts WHERE user_id = ? AND id = ?`, userID, id)
	p, err := scanPost(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, social.ErrPostNotFound
	}
	if err != nil {
		return nil, err
	}

	return p, nil
}

// CreatePost inserts a post.
func (r *SocialRepository) CreatePost(ctx context.Context, p *social.Post) error {
	var scheduledAt int64
	if p.ScheduledAt != nil {
		scheduledAt = p.ScheduledAt.UnixMilli()
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO social_posts (`+postColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.UserID, p.OrgID, p.Body, p.LinkURL, p.ImageURL, p.MediaID, string(p.Status), scheduledAt, p.Attempts,
		p.FacebookPostID, p.PermalinkURL, p.LastError, p.CreatedBy,
		p.CreatedAt.UnixMilli(), p.UpdatedAt.UnixMilli(), 0,
	)

	return err
}

// UpdatePost writes the editable fields and state of a post.
func (r *SocialRepository) UpdatePost(ctx context.Context, p *social.Post) error {
	var scheduledAt int64
	if p.ScheduledAt != nil {
		scheduledAt = p.ScheduledAt.UnixMilli()
	}
	_, err := r.db.ExecContext(ctx, `
		UPDATE social_posts SET body = ?, link_url = ?, image_url = ?, media_id = ?, status = ?, scheduled_at = ?,
			last_error = ?, updated_at = ?
		WHERE user_id = ? AND id = ?`,
		p.Body, p.LinkURL, p.ImageURL, p.MediaID, string(p.Status), scheduledAt, p.LastError,
		p.UpdatedAt.UnixMilli(), p.UserID, p.ID,
	)

	return err
}

// DeletePost removes one per-user post.
func (r *SocialRepository) DeletePost(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM social_posts WHERE user_id = ? AND id = ?`, userID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return social.ErrPostNotFound
	}

	return nil
}

// DuePosts returns scheduled or retryable failed posts whose time has come,
// joined with the connection that will publish them.
func (r *SocialRepository) DuePosts(ctx context.Context, now time.Time, limit int) ([]social.DuePost, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT p.id, p.user_id, p.org_id, p.body, p.link_url, p.image_url, p.media_id, p.status, p.scheduled_at, p.attempts,
			p.facebook_post_id, p.permalink_url, p.last_error, p.created_by, p.created_at, p.updated_at, p.posted_at,
			c.id, c.user_id, c.org_id, c.provider, c.app_id, c.app_secret_enc, c.page_id, c.page_name, c.page_link,
			c.access_token_enc, c.status, c.last_error, c.last_checked_at, c.connected_by, c.created_at, c.updated_at
		FROM social_posts p
		JOIN social_connections c ON c.user_id = p.user_id AND c.provider = ?
		WHERE p.status IN (?, ?) AND p.scheduled_at > 0 AND p.scheduled_at <= ? AND p.attempts < 5
			AND c.status = ?
		ORDER BY p.scheduled_at ASC
		LIMIT ?`,
		social.ProviderFacebook, social.PostScheduled, social.PostFailed, now.UnixMilli(), social.StatusConnected, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]social.DuePost, 0, limit)
	for rows.Next() {
		var p social.Post
		var c social.Connection
		var status, connStatus string
		var scheduledAt, createdAt, updatedAt, postedAt int64
		var connCreatedAt, connUpdatedAt, lastChecked int64
		err := rows.Scan(
			&p.ID, &p.UserID, &p.OrgID, &p.Body, &p.LinkURL, &p.ImageURL, &p.MediaID, &status, &scheduledAt, &p.Attempts,
			&p.FacebookPostID, &p.PermalinkURL, &p.LastError, &p.CreatedBy,
			&createdAt, &updatedAt, &postedAt,
			&c.ID, &c.UserID, &c.OrgID, &c.Provider, &c.AppID, &c.AppSecretEnc, &c.PageID, &c.PageName, &c.PageLink,
			&c.TokenEnc, &connStatus, &c.LastError, &lastChecked, &c.ConnectedBy, &connCreatedAt, &connUpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		p.Status = social.PostStatus(status)
		p.CreatedAt = time.UnixMilli(createdAt)
		p.UpdatedAt = time.UnixMilli(updatedAt)
		if scheduledAt > 0 {
			t := time.UnixMilli(scheduledAt)
			p.ScheduledAt = &t
		}
		if postedAt > 0 {
			t := time.UnixMilli(postedAt)
			p.PostedAt = &t
		}
		c.Status = connStatus
		c.CreatedAt = time.UnixMilli(connCreatedAt)
		c.UpdatedAt = time.UnixMilli(connUpdatedAt)
		if lastChecked > 0 {
			t := time.UnixMilli(lastChecked)
			c.LastCheckedAt = &t
		}
		out = append(out, social.DuePost{Post: p, Connection: c})
	}

	return out, rows.Err()
}

// ClaimPost moves a due post to posting. It is the mutual exclusion between
// concurrent workers: only the update that changes the row wins.
func (r *SocialRepository) ClaimPost(ctx context.Context, id string, now time.Time) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE social_posts SET status = ?, updated_at = ?
		WHERE id = ? AND status IN (?, ?)`,
		social.PostPosting, now.UnixMilli(), id, social.PostScheduled, social.PostFailed)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()

	return n == 1, err
}

// MarkPosted records a successful publish.
func (r *SocialRepository) MarkPosted(ctx context.Context, id, facebookPostID, permalink string, at time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE social_posts SET status = ?, facebook_post_id = ?, permalink_url = ?, last_error = '',
			posted_at = ?, updated_at = ?
		WHERE id = ?`,
		social.PostPosted, facebookPostID, permalink, at.UnixMilli(), at.UnixMilli(), id)

	return err
}

// MarkFailed records a failed publish. A terminal failure stops retrying;
// otherwise retryAt schedules the next attempt.
func (r *SocialRepository) MarkFailed(ctx context.Context, id, message string, retryAt time.Time, terminal bool) error {
	if terminal {
		_, err := r.db.ExecContext(ctx, `
			UPDATE social_posts SET status = ?, attempts = attempts + 1, last_error = ?,
				scheduled_at = 0, updated_at = ?
			WHERE id = ?`,
			social.PostFailed, message, time.Now().UnixMilli(), id)

		return err
	}

	_, err := r.db.ExecContext(ctx, `
		UPDATE social_posts SET status = ?, attempts = attempts + 1, last_error = ?,
			scheduled_at = ?, updated_at = ?
		WHERE id = ?`,
		social.PostFailed, message, retryAt.UnixMilli(), time.Now().UnixMilli(), id)

	return err
}

// SetReaction records the Page's reaction to one post. Facebook allows one
// reaction per Page per post, so a second reaction replaces the first.
func (r *SocialRepository) SetReaction(ctx context.Context, userID, postID, reaction string) error {
	now := time.Now().UnixMilli()
	_, err := r.db.ExecContext(ctx, `
INSERT INTO social_reactions (user_id, post_id, reaction, created_at, updated_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(user_id, post_id) DO UPDATE SET
reaction = excluded.reaction,
updated_at = excluded.updated_at`,
		userID, postID, reaction, now, now)

	return err
}

// ClearReaction forgets the Page's reaction to one post.
func (r *SocialRepository) ClearReaction(ctx context.Context, userID, postID string) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM social_reactions WHERE user_id = ? AND post_id = ?`, userID, postID)

	return err
}

// ReactionsForPosts returns the Page's reaction per post for the given ids.
func (r *SocialRepository) ReactionsForPosts(ctx context.Context, userID string, postIDs []string) (map[string]string, error) {
	out := make(map[string]string, len(postIDs))
	if len(postIDs) == 0 {
		return out, nil
	}

	placeholders := make([]string, len(postIDs))
	args := make([]any, 0, len(postIDs)+1)
	args = append(args, userID)
	for i, id := range postIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}

	rows, err := r.db.QueryContext(ctx,
		`SELECT post_id, reaction FROM social_reactions WHERE user_id = ? AND post_id IN (`+strings.Join(placeholders, ",")+`)`,
		args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var postID, reaction string
		if err := rows.Scan(&postID, &reaction); err != nil {
			return nil, err
		}
		out[postID] = reaction
	}

	return out, rows.Err()
}
