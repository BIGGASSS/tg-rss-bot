package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"tg-rss-bot/internal/rss"
	"tg-rss-bot/internal/storage"
)

func TestAddFeedSeedsSeenAndRejectsInvalidFeed(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	server := newMutableFeedServer()
	defer server.Close()

	now := time.Date(2025, 3, 16, 10, 0, 0, 0, time.UTC)
	server.Set(feedXML([]feedEntry{
		{GUID: "item-a", Title: "Item A", Link: "https://example.com/a", Description: "first", PublishedAt: now},
	}))

	repo := newServiceTestRepository(t, ctx)
	defer repo.Close()

	fetcher := rss.NewFetcher(server.Client(), "test-agent")
	svc := NewFeedService(repo, fetcher)

	feed, err := svc.AddFeed(ctx, server.URL(), "Example Feed")
	if err != nil {
		t.Fatalf("AddFeed returned error: %v", err)
	}

	seen, err := repo.HasSeenItem(ctx, feed.ID, "item-a")
	if err != nil {
		t.Fatalf("HasSeenItem returned error: %v", err)
	}
	if !seen {
		t.Fatalf("expected seeded item to be seen")
	}

	if _, err := svc.AddFeed(ctx, "http://127.0.0.1:1/rss.xml", "Broken Feed"); err == nil {
		t.Fatalf("expected invalid feed add to fail")
	}
}

func TestModifyFeedURLReseedsAndFetchLatestDoesNotMarkSeen(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	originalServer := newMutableFeedServer()
	defer originalServer.Close()

	newServer := newMutableFeedServer()
	defer newServer.Close()

	t1 := time.Date(2025, 3, 16, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(1 * time.Hour)
	t3 := t2.Add(1 * time.Hour)

	originalServer.Set(feedXML([]feedEntry{
		{GUID: "item-a", Title: "Item A", Link: "https://example.com/a", Description: "first", PublishedAt: t1},
	}))
	newServer.Set(feedXML([]feedEntry{
		{GUID: "item-b", Title: "Item B", Link: "https://example.com/b", Description: "second", PublishedAt: t2},
	}))

	repo := newServiceTestRepository(t, ctx)
	defer repo.Close()

	fetcher := rss.NewFetcher(originalServer.Client(), "test-agent")
	svc := NewFeedService(repo, fetcher)

	feed, err := svc.AddFeed(ctx, originalServer.URL(), "Example Feed")
	if err != nil {
		t.Fatalf("AddFeed returned error: %v", err)
	}

	svc.fetcher = rss.NewFetcher(newServer.Client(), "test-agent")
	feed, err = svc.ModifyFeed(ctx, feed.ID, newServer.URL(), "Renamed Feed")
	if err != nil {
		t.Fatalf("ModifyFeed returned error: %v", err)
	}
	if feed.Name != "Renamed Feed" {
		t.Fatalf("expected renamed feed, got %q", feed.Name)
	}

	seen, err := repo.HasSeenItem(ctx, feed.ID, "item-b")
	if err != nil {
		t.Fatalf("HasSeenItem returned error: %v", err)
	}
	if !seen {
		t.Fatalf("expected reseeded item to be seen after URL change")
	}

	newServer.Set(feedXML([]feedEntry{
		{GUID: "item-c", Title: "Item C", Link: "https://example.com/c", Description: "third", PublishedAt: t3},
		{GUID: "item-b", Title: "Item B", Link: "https://example.com/b", Description: "second", PublishedAt: t2},
	}))

	before, err := repo.HasSeenItem(ctx, feed.ID, "item-c")
	if err != nil {
		t.Fatalf("HasSeenItem returned error: %v", err)
	}
	if before {
		t.Fatalf("expected latest candidate to be unseen before FetchLatest")
	}

	gotFeed, item, err := svc.FetchLatest(ctx, feed.ID)
	if err != nil {
		t.Fatalf("FetchLatest returned error: %v", err)
	}
	if gotFeed.ID != feed.ID {
		t.Fatalf("expected latest feed %d, got %d", feed.ID, gotFeed.ID)
	}
	if item.ItemKey != "item-c" {
		t.Fatalf("expected newest item-c, got %q", item.ItemKey)
	}

	after, err := repo.HasSeenItem(ctx, feed.ID, "item-c")
	if err != nil {
		t.Fatalf("HasSeenItem returned error: %v", err)
	}
	if after {
		t.Fatalf("expected FetchLatest not to mark item seen")
	}
}

func newServiceTestRepository(t *testing.T, ctx context.Context) *storage.SQLiteRepository {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.db")
	repo, err := storage.NewSQLiteRepository(ctx, path)
	if err != nil {
		t.Fatalf("NewSQLiteRepository returned error: %v", err)
	}
	return repo
}

type mutableFeedServer struct {
	mu     sync.RWMutex
	body   string
	server *httptest.Server
}

func newMutableFeedServer() *mutableFeedServer {
	m := &mutableFeedServer{}
	m.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.RLock()
		defer m.mu.RUnlock()
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = fmt.Fprint(w, m.body)
	}))
	return m
}

func (m *mutableFeedServer) Close() {
	m.server.Close()
}

func (m *mutableFeedServer) Set(body string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.body = body
}

func (m *mutableFeedServer) URL() string {
	return m.server.URL
}

func (m *mutableFeedServer) Client() *http.Client {
	return m.server.Client()
}

type feedEntry struct {
	GUID        string
	Title       string
	Link        string
	Description string
	PublishedAt time.Time
}

func feedXML(items []feedEntry) string {
	body := `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel><title>Example</title><link>https://example.com</link><description>Example feed</description>`
	for _, item := range items {
		body += fmt.Sprintf(
			"<item><guid>%s</guid><title>%s</title><link>%s</link><description>%s</description><pubDate>%s</pubDate></item>",
			item.GUID,
			item.Title,
			item.Link,
			item.Description,
			item.PublishedAt.Format(time.RFC1123Z),
		)
	}
	body += "</channel></rss>"
	return body
}
