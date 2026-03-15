package storage

import (
	"context"
	"path/filepath"
	"testing"

	"tg-rss-bot/internal/models"
)

func TestSQLiteRepositoryCRUDAndSeenItems(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := newTestRepository(t, ctx)
	defer repo.Close()

	feed := models.Feed{Name: "Example", URL: "https://example.com/feed.xml"}
	if err := repo.CreateFeed(ctx, &feed); err != nil {
		t.Fatalf("CreateFeed returned error: %v", err)
	}
	if feed.ID == 0 {
		t.Fatalf("expected feed ID to be assigned")
	}

	if err := repo.CreateFeed(ctx, &models.Feed{Name: "Duplicate", URL: feed.URL}); err == nil {
		t.Fatalf("expected duplicate URL error")
	}

	feed.Name = "Renamed"
	if err := repo.UpdateFeed(ctx, &feed); err != nil {
		t.Fatalf("UpdateFeed returned error: %v", err)
	}

	got, err := repo.GetFeedByID(ctx, feed.ID)
	if err != nil {
		t.Fatalf("GetFeedByID returned error: %v", err)
	}
	if got.Name != "Renamed" {
		t.Fatalf("expected updated name, got %q", got.Name)
	}

	items := []models.FeedItem{
		{FeedID: feed.ID, ItemKey: "one"},
		{FeedID: feed.ID, ItemKey: "two"},
	}
	if err := repo.RecordSeenItems(ctx, feed.ID, items); err != nil {
		t.Fatalf("RecordSeenItems returned error: %v", err)
	}

	seen, err := repo.HasSeenItem(ctx, feed.ID, "one")
	if err != nil {
		t.Fatalf("HasSeenItem returned error: %v", err)
	}
	if !seen {
		t.Fatalf("expected item to be marked seen")
	}

	if err := repo.DeleteFeed(ctx, feed.ID); err != nil {
		t.Fatalf("DeleteFeed returned error: %v", err)
	}
	if _, err := repo.GetFeedByID(ctx, feed.ID); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func newTestRepository(t *testing.T, ctx context.Context) *SQLiteRepository {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.db")
	repo, err := NewSQLiteRepository(ctx, path)
	if err != nil {
		t.Fatalf("NewSQLiteRepository returned error: %v", err)
	}
	return repo
}
