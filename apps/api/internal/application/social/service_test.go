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
	errFor    map[string]error
	page      domain.PageInfo
	result    domain.PostResult
	posts     []domain.PostInput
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
	conn, err := service.Connect(context.Background(), "org-1", "user-1", appsoc.ConnectionInput{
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

	stored, err := repo.GetConnection(context.Background(), "org-1")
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
	if _, err := service.Connect(context.Background(), "org-1", "user-1", appsoc.ConnectionInput{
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

	_, err := service.Connect(context.Background(), "org-1", "user-1", appsoc.ConnectionInput{
		PageID:      "61597390866583",
		AccessToken: "bad",
	})
	var providerErr *domain.ProviderError
	if !errors.As(err, &providerErr) {
		t.Fatalf("expected provider error, got %v", err)
	}
	if stored, _ := repo.GetConnection(context.Background(), "org-1"); stored != nil {
		t.Fatal("a rejected connection must not be stored")
	}
}

func TestCreatePostValidationAndScheduling(t *testing.T) {
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	service, _, closeStore := newService(t, &fakeClient{}, now)
	defer closeStore()
	ctx := context.Background()

	if _, err := service.CreatePost(ctx, "org-1", "user-1", appsoc.NewPost{Body: "   "}); err == nil {
		t.Fatal("empty body must be rejected")
	} else {
		var validation *domain.ValidationError
		if !errors.As(err, &validation) {
			t.Fatalf("expected validation error, got %v", err)
		}
	}

	draft, err := service.CreatePost(ctx, "org-1", "user-1", appsoc.NewPost{Body: "Hello"})
	if err != nil {
		t.Fatalf("draft: %v", err)
	}
	if draft.Status != domain.PostDraft || draft.ScheduledAt != nil {
		t.Fatalf("draft state: %+v", draft)
	}

	past := now.Add(-time.Hour).UnixMilli()
	scheduled, err := service.CreatePost(ctx, "org-1", "user-1", appsoc.NewPost{Body: "Later", ScheduledAt: &past})
	if err != nil {
		t.Fatalf("scheduled: %v", err)
	}
	if scheduled.Status != domain.PostScheduled || scheduled.ScheduledAt == nil || scheduled.ScheduledAt.Before(now) {
		t.Fatalf("scheduled state: %+v", scheduled)
	}
}

func TestUpdateRefusesPublishedPosts(t *testing.T) {
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	service, repo, closeStore := newService(t, &fakeClient{}, now)
	defer closeStore()
	ctx := context.Background()

	post, err := service.CreatePost(ctx, "org-1", "user-1", appsoc.NewPost{Body: "Hello"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := repo.MarkPosted(ctx, post.ID, "fb-1", "https://facebook.com/1", now); err != nil {
		t.Fatalf("mark posted: %v", err)
	}

	body := "changed"
	if _, err := service.UpdatePost(ctx, "org-1", post.ID, appsoc.PostPatch{Body: &body}); !errors.Is(err, domain.ErrPostLocked) {
		t.Fatalf("expected ErrPostLocked, got %v", err)
	}
}

func TestPostNowRequiresConnection(t *testing.T) {
	now := time.Now()
	service, _, closeStore := newService(t, &fakeClient{}, now)
	defer closeStore()
	ctx := context.Background()

	post, err := service.CreatePost(ctx, "org-1", "user-1", appsoc.NewPost{Body: "Hello"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := service.PostNow(ctx, "org-1", post.ID); !errors.Is(err, domain.ErrNotConnected) {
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
	post, err := service.CreatePost(ctx, "org-1", "user-1", appsoc.NewPost{Body: "Hello", LinkURL: "https://vyzorix.com", ScheduledAt: &at})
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
	stored, err := repo.GetPost(ctx, "org-1", post.ID)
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
	transient, err := service.CreatePost(ctx, "org-1", "user-1", appsoc.NewPost{Body: "Retry", ScheduledAt: &at})
	if err != nil {
		t.Fatalf("create transient: %v", err)
	}
	permanent, err := service.CreatePost(ctx, "org-1", "user-1", appsoc.NewPost{Body: "Permanent", ScheduledAt: &at})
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
	stored, _ := repo.GetPost(ctx, "org-1", transient.ID)
	if stored.Status != domain.PostFailed || stored.Attempts != 1 || stored.ScheduledAt == nil || !stored.ScheduledAt.After(now) {
		t.Fatalf("transient failure state: %+v", stored)
	}

	// A permanent error is terminal: no retry time.
	stored, _ = repo.GetPost(ctx, "org-1", permanent.ID)
	if stored.Status != domain.PostFailed || stored.Attempts != 1 || stored.ScheduledAt != nil {
		t.Fatalf("permanent failure state: %+v", stored)
	}
}

func TestRepositoryIsOrgScoped(t *testing.T) {
	now := time.Now()
	service, repo, closeStore := newService(t, &fakeClient{}, now)
	defer closeStore()
	ctx := context.Background()

	post, err := service.CreatePost(ctx, "org-1", "user-1", appsoc.NewPost{Body: "Hello"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := repo.GetPost(ctx, "org-2", post.ID); !errors.Is(err, domain.ErrPostNotFound) {
		t.Fatalf("expected org isolation, got %v", err)
	}
	if posts, err := repo.ListPosts(ctx, "org-2", 10); err != nil || len(posts) != 0 {
		t.Fatalf("org-2 must not see org-1 posts: %v %d", err, len(posts))
	}
}
