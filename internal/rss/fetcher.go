package rss

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"

	"tg-rss-bot/internal/models"
)

type Fetcher interface {
	Fetch(ctx context.Context, url string) ([]models.FeedItem, error)
}

type HTTPFetcher struct {
	parser *gofeed.Parser
}

func NewFetcher(client *http.Client, userAgent string) *HTTPFetcher {
	parser := gofeed.NewParser()
	parser.Client = client
	parser.UserAgent = userAgent
	return &HTTPFetcher{parser: parser}
}

func (f *HTTPFetcher) Fetch(ctx context.Context, url string) ([]models.FeedItem, error) {
	feed, err := f.parser.ParseURLWithContext(url, ctx)
	if err != nil {
		return nil, fmt.Errorf("parse feed: %w", err)
	}

	items := make([]models.FeedItem, 0, len(feed.Items))
	for _, item := range feed.Items {
		if item == nil {
			continue
		}
		key := BuildItemKey(item)
		if key == "" {
			continue
		}

		items = append(items, models.FeedItem{
			ItemKey:     key,
			Title:       strings.TrimSpace(item.Title),
			Link:        strings.TrimSpace(item.Link),
			Summary:     pickSummary(item),
			PublishedAt: pickPublishedAt(item),
		})
	}

	return items, nil
}

func BuildItemKey(item *gofeed.Item) string {
	if item == nil {
		return ""
	}

	if guid := strings.TrimSpace(item.GUID); guid != "" {
		return guid
	}
	if link := strings.TrimSpace(item.Link); link != "" {
		return link
	}

	title := strings.TrimSpace(item.Title)
	if title == "" {
		return ""
	}

	publishedAt := pickPublishedAt(item)
	if publishedAt == nil {
		return ""
	}

	sum := sha1.Sum([]byte(strings.ToLower(title) + "|" + publishedAt.UTC().Format(time.RFC3339Nano)))
	return hex.EncodeToString(sum[:])
}

func SortOldestFirst(items []models.FeedItem) {
	sort.SliceStable(items, func(i, j int) bool {
		left := items[i].PublishedAt
		right := items[j].PublishedAt
		switch {
		case left == nil || right == nil:
			return false
		default:
			return left.Before(*right)
		}
	})
}

func NewestItem(items []models.FeedItem) (models.FeedItem, bool) {
	if len(items) == 0 {
		return models.FeedItem{}, false
	}

	bestIndex := 0
	bestTime := items[0].PublishedAt
	for i := 1; i < len(items); i++ {
		current := items[i].PublishedAt
		switch {
		case bestTime == nil && current != nil:
			bestIndex = i
			bestTime = current
		case bestTime != nil && current != nil && current.After(*bestTime):
			bestIndex = i
			bestTime = current
		}
	}

	return items[bestIndex], true
}

func pickPublishedAt(item *gofeed.Item) *time.Time {
	if item.PublishedParsed != nil {
		value := item.PublishedParsed.UTC()
		return &value
	}
	if item.UpdatedParsed != nil {
		value := item.UpdatedParsed.UTC()
		return &value
	}
	return nil
}

func pickSummary(item *gofeed.Item) string {
	if item == nil {
		return ""
	}
	if strings.TrimSpace(item.Description) != "" {
		return item.Description
	}
	return item.Content
}
