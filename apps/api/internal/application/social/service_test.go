package social_test

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	appsoc "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/social"
	domain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/social"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
)

type fakeClient struct {
	verifyErr error
	uploadErr error
	updateErr error
	deleteErr error
	errFor    map[string]error
	page      domain.PageInfo
	result    domain.PostResult
	mediaID   string
	posts     []domain.PostInput
	uploaded  []byte
	updated   []string
	deleted   []string
}

func (f *fakeClient) Verify(context.Context) (*domain.PageInfo, error) {
	if f.verifyErr != nil {
		return nil, f.verifyErr
	}
	page := f.page

	return &page, nil
}

func (f *fakeClient) ResolvePage(context.Context) (string, string, error) {
	if f.verifyErr != nil {
		return "", "", f.verifyErr
	}
	id := f.page.ID
	if id == "" {
		id = "61597390866583"
	}

	return id, "page-token", nil
}

func (f *fakeClient) UploadPhoto(_ context.Context, _, _ string, data []byte) (string, error) {
	if f.uploadErr != nil {
		return "", f.uploadErr
	}
	f.uploaded = data
	if f.mediaID != "" {
		return f.mediaID, nil
	}

	return "media-1", nil
}

func (f *fakeClient) UpdatePost(_ context.Context, facebookPostID, message string) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	f.updated = append(f.updated, facebookPostID+": "+message)

	return nil
}

func (f *fakeClient) DeletePost(_ context.Context, facebookPostID string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deleted = append(f.deleted, facebookPostID)

	return nil
}

func (f *fakeClient) Overview(context.Context) (*domain.PageOverview, error) {
	return &domain.PageOverview{ID: "61597390866583", Name: "Vyzorix", FollowersCount: 12, PostCount: 3}, nil
}

func (f *fakeClient) Feed(context.Context, int, string) ([]domain.FeedPost, string, error) {
	return []domain.FeedPost{{ID: "p1", Message: "hello", Likes: 2}}, "", nil
}

func (f *fakeClient) Stories(context.Context) ([]domain.Story, error) {
	return []domain.Story{{ID: "story-1", MediaType: "photo", MediaURL: "https://cdn.example/s.jpg"}}, nil
}

func (f *fakeClient) CreateStory(_ context.Context, mediaID, _ string) (*domain.PostResult, error) {
	return &domain.PostResult{ID: "story-" + mediaID}, nil
}

func (f *fakeClient) Comments(context.Context, string, int) ([]domain.Comment, error) {
	return []domain.Comment{{ID: "c1", Message: "nice"}}, nil
}

func (f *fakeClient) CreateComment(_ context.Context, postID, message string) (*domain.Comment, error) {
	return &domain.Comment{ID: "c2", PostID: postID, Message: message}, nil
}

func (f *fakeClient) DeleteComment(context.Context, string) error { return nil }

func (f *fakeClient) LikeComment(context.Context, string) error { return nil }

func (f *fakeClient) React(context.Context, string, domain.Reaction) error { return nil }

func (f *fakeClient) Unreact(context.Context, string, domain.Reaction) error { return nil }

func (f *fakeClient) Share(_ context.Context, postID, _ string) (*domain.PostResult, error) {
	return &domain.PostResult{ID: "share-1", Permalink: postID}, nil
}

func (f *fakeClient) CreatePost(_ context.Context, in domain.PostInput) (*domain.PostResult, error) {
	if err := f.errFor[in.Message]; err != nil {
		return nil, err
	}
	f.posts = append(f.posts, in)
	result := f.result

	return &result, nil
}

func newService(t *testing.T, client *fakeClient, now time.Time) (*appsoc.Service, domain.Repository, func()) {
	t.Helper()
	store, err := storage.Open(storage.DefaultConfig(filepath.Join(t.TempDir(), "social.db")))
	if err != nil {
		t.Fatalf("open storage: %v", err)
	}
	repo := storage.NewSocialRepository(store.DB())
	service := appsoc.NewService(repo, "test-encryption-key", func(_, _ string) domain.Client {
		return client
	}, slog.New(slog.DiscardHandler)).WithClock(func() time.Time { return now })

	return service, repo, func() { _ = store.Close() }
}

func connect(t *testing.T, service *appsoc.Service) *domain.Connection {
	t.Helper()
	conn, err := service.Connect(context.Background(), "user-1", appsoc.ConnectionInput{
		AppID:       "1701534038300228",
		AppSecret:   "app-secret",
		PageID:      "61597390866583",
		AccessToken: "page-token",
	})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	return conn
}

func TestConnectVerifiesAndEncrypts(t *testing.T) {
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	client := &fakeClient{page: domain.PageInfo{ID: "61597390866583", Name: "Vyzorix", Link: "https://facebook.com/vyzorix"}}
	service, repo, closeStore := newService(t, client, now)
	defer closeStore()

	conn := connect(t, service)
	if conn.PageName != "Vyzorix" || conn.Status != domain.StatusConnected {
		t.Fatalf("unexpected connection: %+v", conn)
	}

	stored, err := repo.GetConnection(context.Background(), "user-1")
	if err != nil || stored == nil {
		t.Fatalf("stored connection: %v", err)
	}
	if stored.TokenEnc == "page-token" || stored.AppSecretEnc == "app-secret" {
		t.Fatal("secrets were stored in plaintext")
	}
	if stored.TokenEnc == "" || stored.AppSecretEnc == "" {
		t.Fatal("secrets were not stored")
	}

	// A blank token on update must reuse the encrypted one and still verify.
	if _, err := service.Connect(context.Background(), "user-1", appsoc.ConnectionInput{
		AppID:  "1701534038300228",
		PageID: "61597390866583",
	}); err != nil {
		t.Fatalf("reconnect with stored token: %v", err)
	}
}

func TestConnectRejectsWhenProviderRejects(t *testing.T) {
	now := time.Now()
	client := &fakeClient{verifyErr: &domain.ProviderError{Message: "Invalid OAuth access token", Code: 190}}
	service, repo, closeStore := newService(t, client, now)
	defer closeStore()

	_, err := service.Connect(context.Background(), "user-1", appsoc.ConnectionInput{
		PageID:      "61597390866583",
		AccessToken: "bad",
	})
	var providerErr *domain.ProviderError
	if !errors.As(err, &providerErr) {
		t.Fatalf("expected provider error, got %v", err)
	}
	if stored, _ := repo.GetConnection(context.Background(), "user-1"); stored != nil {
		t.Fatal("a rejected connection must not be stored")
	}
}

func TestCreatePostValidationAndScheduling(t *testing.T) {
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	service, _, closeStore := newService(t, &fakeClient{}, now)
	defer closeStore()
	ctx := context.Background()

	if _, err := service.CreatePost(ctx, "user-1", appsoc.NewPost{Body: "   "}); err == nil {
		t.Fatal("empty body must be rejected")
	} else {
		var validation *domain.ValidationError
		if !errors.As(err, &validation) {
			t.Fatalf("expected validation error, got %v", err)
		}
	}

	draft, err := service.CreatePost(ctx, "user-1", appsoc.NewPost{Body: "Hello"})
	if err != nil {
		t.Fatalf("draft: %v", err)
	}
	if draft.Status != domain.PostDraft || draft.ScheduledAt != nil {
		t.Fatalf("draft state: %+v", draft)
	}

	past := now.Add(-time.Hour).UnixMilli()
	scheduled, err := service.CreatePost(ctx, "user-1", appsoc.NewPost{Body: "Later", ScheduledAt: &past})
	if err != nil {
		t.Fatalf("scheduled: %v", err)
	}
	if scheduled.Status != domain.PostScheduled || scheduled.ScheduledAt == nil || scheduled.ScheduledAt.Before(now) {
		t.Fatalf("scheduled state: %+v", scheduled)
	}
}

func TestUpdatePublishedPostChangesMessageOnFacebook(t *testing.T) {
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	client := &fakeClient{page: domain.PageInfo{ID: "61597390866583", Name: "Vyzorix"}}
	service, repo, closeStore := newService(t, client, now)
	defer closeStore()
	ctx := context.Background()

	connect(t, service)
	post, err := service.CreatePost(ctx, "user-1", appsoc.NewPost{Body: "Hello"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := repo.MarkPosted(ctx, post.ID, "fb-1", "https://facebook.com/1", now); err != nil {
		t.Fatalf("mark posted: %v", err)
	}

	body := "changed"
	updated, err := service.UpdatePost(ctx, "user-1", post.ID, appsoc.PostPatch{Body: &body})
	if err != nil {
		t.Fatalf("update published: %v", err)
	}
	if updated.Body != "changed" {
		t.Fatalf("local body not updated: %q", updated.Body)
	}
	if len(client.updated) != 1 || client.updated[0] != "fb-1: changed" {
		t.Fatalf("Facebook was not updated: %+v", client.updated)
	}

	link := "https://example.com"
	if _, err := service.UpdatePost(ctx, "user-1", post.ID, appsoc.PostPatch{LinkURL: &link}); err == nil {
		t.Fatal("a published post must reject non-message fields")
	}
}

func TestUploadMediaRequiresConnectionAndImage(t *testing.T) {
	now := time.Now()
	client := &fakeClient{}
	service, _, closeStore := newService(t, client, now)
	defer closeStore()
	ctx := context.Background()

	if _, err := service.UploadMedia(ctx, "user-1", "a.png", "image/png", []byte("img")); !errors.Is(err, domain.ErrNotConnected) {
		t.Fatalf("expected ErrNotConnected, got %v", err)
	}

	connect(t, service)
	mediaID, err := service.UploadMedia(ctx, "user-1", "a.png", "image/png", []byte("img"))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if mediaID != "media-1" || string(client.uploaded) != "img" {
		t.Fatalf("unexpected upload: %q %q", mediaID, client.uploaded)
	}

	if _, err := service.UploadMedia(ctx, "user-1", "a.txt", "text/plain", []byte("no")); err == nil {
		t.Fatal("non-image uploads must be rejected")
	}
}

func TestDeletePublishedPostRemovesItFromFacebook(t *testing.T) {
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	client := &fakeClient{}
	service, repo, closeStore := newService(t, client, now)
	defer closeStore()
	ctx := context.Background()

	connect(t, service)
	post, err := service.CreatePost(ctx, "user-1", appsoc.NewPost{Body: "Hello"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := repo.MarkPosted(ctx, post.ID, "fb-9", "https://facebook.com/9", now); err != nil {
		t.Fatalf("mark posted: %v", err)
	}

	if err := service.DeletePost(ctx, "user-1", post.ID); err != nil {
		t.Fatalf("delete published: %v", err)
	}
	if len(client.deleted) != 1 || client.deleted[0] != "fb-9" {
		t.Fatalf("Facebook delete not called: %+v", client.deleted)
	}
	stored, err := repo.GetPost(ctx, "user-1", post.ID)
	if err != nil {
		t.Fatalf("get post: %v", err)
	}
	if stored.Status != domain.PostDeleted {
		t.Fatalf("expected deleted status, got %s", stored.Status)
	}
}

func TestPostNowRequiresConnection(t *testing.T) {
	now := time.Now()
	service, _, closeStore := newService(t, &fakeClient{}, now)
	defer closeStore()
	ctx := context.Background()

	post, err := service.CreatePost(ctx, "user-1", appsoc.NewPost{Body: "Hello"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := service.PostNow(ctx, "user-1", post.ID); !errors.Is(err, domain.ErrNotConnected) {
		t.Fatalf("expected ErrNotConnected, got %v", err)
	}
}

func TestRunDuePublishesAndRecordsResult(t *testing.T) {
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	client := &fakeClient{
		page:   domain.PageInfo{ID: "61597390866583", Name: "Vyzorix"},
		result: domain.PostResult{ID: "61597390866583_1", Permalink: "https://facebook.com/1"},
	}
	service, repo, closeStore := newService(t, client, now)
	defer closeStore()
	ctx := context.Background()

	connect(t, service)
	at := now.Add(-time.Minute).UnixMilli()
	post, err := service.CreatePost(ctx, "user-1", appsoc.NewPost{Body: "Hello", LinkURL: "https://vyzorix.com", ScheduledAt: &at})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	published, err := service.RunDue(ctx)
	if err != nil {
		t.Fatalf("run due: %v", err)
	}
	if published != 1 {
		t.Fatalf("expected one publish, got %d", published)
	}
	stored, err := repo.GetPost(ctx, "user-1", post.ID)
	if err != nil {
		t.Fatalf("get post: %v", err)
	}
	if stored.Status != domain.PostPosted || stored.FacebookPostID != "61597390866583_1" || stored.PermalinkURL == "" {
		t.Fatalf("posted state: %+v", stored)
	}
	if len(client.posts) != 1 || client.posts[0].Link != "https://vyzorix.com" {
		t.Fatalf("unexpected publish input: %+v", client.posts)
	}
}

func TestRunDueRetriesTransientAndStopsOnPermanent(t *testing.T) {
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	client := &fakeClient{page: domain.PageInfo{ID: "61597390866583", Name: "Vyzorix"}}
	service, repo, closeStore := newService(t, client, now)
	defer closeStore()
	ctx := context.Background()

	connect(t, service)
	at := now.Add(-time.Minute).UnixMilli()
	transient, err := service.CreatePost(ctx, "user-1", appsoc.NewPost{Body: "Retry", ScheduledAt: &at})
	if err != nil {
		t.Fatalf("create transient: %v", err)
	}
	permanent, err := service.CreatePost(ctx, "user-1", appsoc.NewPost{Body: "Permanent", ScheduledAt: &at})
	if err != nil {
		t.Fatalf("create permanent: %v", err)
	}

	client.errFor = map[string]error{
		"Retry":     &domain.ProviderError{Message: "rate limited", Code: 613, Transient: true},
		"Permanent": &domain.ProviderError{Message: "permission denied", Code: 200, Transient: false},
	}
	if _, err := service.RunDue(ctx); err != nil {
		t.Fatalf("run due: %v", err)
	}
	stored, _ := repo.GetPost(ctx, "user-1", transient.ID)
	if stored.Status != domain.PostFailed || stored.Attempts != 1 || stored.ScheduledAt == nil || !stored.ScheduledAt.After(now) {
		t.Fatalf("transient failure state: %+v", stored)
	}

	// A permanent error is terminal: no retry time.
	stored, _ = repo.GetPost(ctx, "user-1", permanent.ID)
	if stored.Status != domain.PostFailed || stored.Attempts != 1 || stored.ScheduledAt != nil {
		t.Fatalf("permanent failure state: %+v", stored)
	}
}

func TestRepositoryIsOrgScoped(t *testing.T) {
	now := time.Now()
	service, repo, closeStore := newService(t, &fakeClient{}, now)
	defer closeStore()
	ctx := context.Background()

	post, err := service.CreatePost(ctx, "user-1", appsoc.NewPost{Body: "Hello"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := repo.GetPost(ctx, "user-2", post.ID); !errors.Is(err, domain.ErrPostNotFound) {
		t.Fatalf("expected org isolation, got %v", err)
	}
	if posts, err := repo.ListPosts(ctx, "user-2", 10); err != nil || len(posts) != 0 {
		t.Fatalf("user-2 must not see user-1 posts: %v %d", err, len(posts))
	}
}

func TestPageModulesRequireConnectionAndDelegate(t *testing.T) {
	now := time.Now()
	client := &fakeClient{page: domain.PageInfo{ID: "61597390866583", Name: "Vyzorix"}}
	service, _, closeStore := newService(t, client, now)
	defer closeStore()
	ctx := context.Background()

	if _, err := service.Overview(ctx, "user-1"); !errors.Is(err, domain.ErrNotConnected) {
		t.Fatalf("expected ErrNotConnected, got %v", err)
	}

	connect(t, service)
	overview, err := service.Overview(ctx, "user-1")
	if err != nil || overview.FollowersCount != 12 {
		t.Fatalf("overview: %v %+v", err, overview)
	}
	posts, _, err := service.Feed(ctx, "user-1", 10, "")
	if err != nil || len(posts) != 1 || posts[0].Message != "hello" {
		t.Fatalf("feed: %v %+v", err, posts)
	}
	comments, err := service.Comments(ctx, "user-1", "p1", 10)
	if err != nil || len(comments) != 1 {
		t.Fatalf("comments: %v %+v", err, comments)
	}
	comment, err := service.CreateComment(ctx, "user-1", "p1", "nice")
	if err != nil || comment.ID == "" {
		t.Fatalf("create comment: %v %+v", err, comment)
	}
	if err := service.React(ctx, "user-1", "p1", domain.ReactionLike); err != nil {
		t.Fatalf("react: %v", err)
	}
	if err := service.React(ctx, "user-1", "p1", "BOGUS"); err == nil {
		t.Fatal("an invalid reaction must be rejected")
	}
	share, err := service.Share(ctx, "user-1", "p1", "look")
	if err != nil || share.ID != "share-1" {
		t.Fatalf("share: %v %+v", err, share)
	}
}

func TestReactionTrackingFollowsThePage(t *testing.T) {
	now := time.Now()
	client := &fakeClient{page: domain.PageInfo{ID: "61597390866583", Name: "Vyzorix"}}
	service, repo, closeStore := newService(t, client, now)
	defer closeStore()
	ctx := context.Background()

	connect(t, service)
	if err := service.React(ctx, "user-1", "p1", domain.ReactionLike); err != nil {
		t.Fatalf("react: %v", err)
	}
	reactions, err := repo.ReactionsForPosts(ctx, "user-1", []string{"p1"})
	if err != nil || reactions["p1"] != "LIKE" {
		t.Fatalf("reaction not tracked: %v %+v", err, reactions)
	}
	posts, _, err := service.Feed(ctx, "user-1", 10, "")
	if err != nil || len(posts) != 1 || posts[0].MyReaction != "LIKE" {
		t.Fatalf("feed did not annotate the reaction: %v %+v", err, posts)
	}

	if err := service.Unreact(ctx, "user-1", "p1", domain.ReactionLike); err != nil {
		t.Fatalf("unreact: %v", err)
	}
	reactions, _ = repo.ReactionsForPosts(ctx, "user-1", []string{"p1"})
	if reactions["p1"] != "" {
		t.Fatalf("reaction not cleared: %+v", reactions)
	}
}

func TestConnectionIsPerUser(t *testing.T) {
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	client := &fakeClient{page: domain.PageInfo{ID: "61597390866583", Name: "Vyzorix"}}
	service, repo, closeStore := newService(t, client, now)
	defer closeStore()

	connect(t, service)
	if _, err := service.Connect(context.Background(), "user-2", appsoc.ConnectionInput{
		AppID:       "1701534038300228",
		PageID:      "61597390866583",
		AccessToken: "page-token",
	}); err != nil {
		t.Fatalf("connect user-2: %v", err)
	}

	first, err := repo.GetConnection(context.Background(), "user-1")
	if err != nil || first == nil {
		t.Fatalf("user-1 connection: %v", err)
	}
	second, err := repo.GetConnection(context.Background(), "user-2")
	if err != nil || second == nil {
		t.Fatalf("user-2 connection: %v", err)
	}
	if first.ID == second.ID {
		t.Fatal("each user must own a separate connection")
	}

	if err := service.Disconnect(context.Background(), "user-1"); err != nil {
		t.Fatalf("disconnect user-1: %v", err)
	}
	remaining, err := repo.GetConnection(context.Background(), "user-2")
	if err != nil || remaining == nil {
		t.Fatal("disconnecting one user must not remove another user's connection")
	}
}
