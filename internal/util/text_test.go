package util

import (
	"strings"
	"testing"

	"tg-rss-bot/internal/models"
)

func TestSummaryExcerptStripsHTMLAndTruncates(t *testing.T) {
	t.Parallel()

	input := "<p>Hello <strong>world</strong> &amp; everyone.</p>"
	got := SummaryExcerpt(input, 12)
	if got != "Hello world…" {
		t.Fatalf("unexpected excerpt: %q", got)
	}
}

func TestFormatNotificationUsesFallbackTitle(t *testing.T) {
	t.Parallel()

	text := FormatNotification("Feed", models.FeedItem{
		Link:    "https://example.com/posts/1",
		Summary: "<p>Body</p>",
	})

	if !strings.Contains(text, "[Feed]") {
		t.Fatalf("missing feed name in notification: %q", text)
	}
	if !strings.Contains(text, "example.com") {
		t.Fatalf("missing fallback title in notification: %q", text)
	}
	if !strings.Contains(text, "Body") {
		t.Fatalf("missing summary in notification: %q", text)
	}
}
