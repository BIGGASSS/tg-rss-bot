package scheduler

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"tg-rss-bot/internal/rss"
	"tg-rss-bot/internal/service"
	"tg-rss-bot/internal/storage"
)

func TestPollerRunCycleSendsOnlyNewItems(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	server := newPollerFeedServer()
	defer server.Close()

	t1 := time.Date(2025, 3, 16, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(1 * time.Hour)
	server.Set(feedXML([]feedEntry{
		{GUID: "item-a", Title: "Item A", Link: "https://example.com/a", Description: "first", PublishedAt: t1},
	}))

	repo := newPollerRepository(t, ctx)
	defer repo.Close()

	svc := service.NewFeedService(repo, rss.NewFetcher(server.Client(), "test-agent"))
	feed, err := svc.AddFeed(ctx, server.URL(), "Example Feed")
	if err != nil {
		t.Fatalf("AddFeed returned error: %v", err)
	}

	server.Set(feedXML([]feedEntry{
		{GUID: "item-b", Title: "Item B", Link: "https://example.com/b", Description: "second", PublishedAt: t2},
		{GUID: "item-a", Title: "Item A", Link: "https://example.com/a", Description: "first", PublishedAt: t1},
	}))

	sender := &fakeSender{}
	poller := NewPoller(svc, sender, 12345, time.Minute, 2, log.New(io.Discard, "", 0))

	poller.runCycle(ctx)

	if got := sender.Count(); got != 1 {
		t.Fatalf("expected one sent message, got %d", got)
	}
	seen, err := repo.HasSeenItem(ctx, feed.ID, "item-b")
	if err != nil {
		t.Fatalf("HasSeenItem returned error: %v", err)
	}
	if !seen {
		t.Fatalf("expected new item to be marked seen")
	}

	poller.runCycle(ctx)
	if got := sender.Count(); got != 1 {
		t.Fatalf("expected no duplicate sends on second cycle, got %d", got)
	}
}

func TestPollerSendFailureKeepsItemUnseen(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	server := newPollerFeedServer()
	defer server.Close()

	t1 := time.Date(2025, 3, 16, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(1 * time.Hour)
	server.Set(feedXML([]feedEntry{
		{GUID: "item-a", Title: "Item A", Link: "https://example.com/a", Description: "first", PublishedAt: t1},
	}))

	repo := newPollerRepository(t, ctx)
	defer repo.Close()

	svc := service.NewFeedService(repo, rss.NewFetcher(server.Client(), "test-agent"))
	feed, err := svc.AddFeed(ctx, server.URL(), "Example Feed")
	if err != nil {
		t.Fatalf("AddFeed returned error: %v", err)
	}

	server.Set(feedXML([]feedEntry{
		{GUID: "item-b", Title: "Item B", Link: "https://example.com/b", Description: "second", PublishedAt: t2},
	}))

	sender := &fakeSender{fail: true}
	poller := NewPoller(svc, sender, 12345, time.Minute, 1, log.New(io.Discard, "", 0))

	poller.runCycle(ctx)

	seen, err := repo.HasSeenItem(ctx, feed.ID, "item-b")
	if err != nil {
		t.Fatalf("HasSeenItem returned error: %v", err)
	}
	if seen {
		t.Fatalf("expected failed send to leave item unseen")
	}
}

func newPollerRepository(t *testing.T, ctx context.Context) *storage.SQLiteRepository {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.db")
	repo, err := storage.NewSQLiteRepository(ctx, path)
	if err != nil {
		t.Fatalf("NewSQLiteRepository returned error: %v", err)
	}
	return repo
}

type fakeSender struct {
	mu       sync.Mutex
	messages []string
	fail     bool
}

func (f *fakeSender) SendMessage(_ context.Context, _ int64, text string) error {
	if f.fail {
		return context.DeadlineExceeded
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.messages = append(f.messages, text)
	return nil
}

func (f *fakeSender) Count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.messages)
}

type pollerFeedServer struct {
	mu     sync.RWMutex
	body   string
	server *httptest.Server
}

func newPollerFeedServer() *pollerFeedServer {
	p := &pollerFeedServer{}
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.RLock()
		defer p.mu.RUnlock()
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = io.WriteString(w, p.body)
	}))
	return p
}

func (p *pollerFeedServer) Close() {
	p.server.Close()
}

func (p *pollerFeedServer) Set(body string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.body = body
}

func (p *pollerFeedServer) URL() string {
	return p.server.URL
}

func (p *pollerFeedServer) Client() *http.Client {
	return p.server.Client()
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
		body += "<item><guid>" + item.GUID + "</guid><title>" + item.Title + "</title><link>" + item.Link + "</link><description>" + item.Description + "</description><pubDate>" + item.PublishedAt.Format(time.RFC1123Z) + "</pubDate></item>"
	}
	body += "</channel></rss>"
	return body
}
