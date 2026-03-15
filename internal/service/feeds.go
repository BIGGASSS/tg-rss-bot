package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"tg-rss-bot/internal/models"
	"tg-rss-bot/internal/rss"
	"tg-rss-bot/internal/storage"
)

const maxFeedNameLength = 100

type FeedService struct {
	repo    models.Repository
	fetcher rss.Fetcher
}

func NewFeedService(repo models.Repository, fetcher rss.Fetcher) *FeedService {
	return &FeedService{repo: repo, fetcher: fetcher}
}

func (s *FeedService) AddFeed(ctx context.Context, rawURL, rawName string) (models.Feed, error) {
	feedURL, name, err := validateFeedInput(rawURL, rawName)
	if err != nil {
		return models.Feed{}, err
	}

	items, err := s.fetcher.Fetch(ctx, feedURL)
	if err != nil {
		return models.Feed{}, fmt.Errorf("validate feed: %w", err)
	}

	feed := models.Feed{Name: name, URL: feedURL}
	if err := s.repo.CreateFeed(ctx, &feed); err != nil {
		if errors.Is(err, storage.ErrDuplicate) {
			return models.Feed{}, err
		}
		return models.Feed{}, fmt.Errorf("create feed: %w", err)
	}

	for i := range items {
		items[i].FeedID = feed.ID
	}
	if err := s.repo.RecordSeenItems(ctx, feed.ID, items); err != nil {
		return models.Feed{}, fmt.Errorf("seed seen items: %w", err)
	}

	return feed, nil
}

func (s *FeedService) ListFeeds(ctx context.Context) ([]models.Feed, error) {
	return s.repo.ListFeeds(ctx)
}

func (s *FeedService) DeleteFeed(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("feed id must be greater than zero")
	}
	return s.repo.DeleteFeed(ctx, id)
}

func (s *FeedService) ModifyFeed(ctx context.Context, id int64, rawURL, rawName string) (models.Feed, error) {
	if id <= 0 {
		return models.Feed{}, fmt.Errorf("feed id must be greater than zero")
	}

	feed, err := s.repo.GetFeedByID(ctx, id)
	if err != nil {
		return models.Feed{}, err
	}

	feedURL, name, err := validateFeedInput(rawURL, rawName)
	if err != nil {
		return models.Feed{}, err
	}

	items, err := s.fetcher.Fetch(ctx, feedURL)
	if err != nil {
		return models.Feed{}, fmt.Errorf("validate feed: %w", err)
	}

	urlChanged := !strings.EqualFold(feed.URL, feedURL)
	feed.Name = name
	feed.URL = feedURL
	if err := s.repo.UpdateFeed(ctx, &feed); err != nil {
		return models.Feed{}, err
	}

	if urlChanged {
		for i := range items {
			items[i].FeedID = feed.ID
		}
		if err := s.repo.RecordSeenItems(ctx, feed.ID, items); err != nil {
			return models.Feed{}, fmt.Errorf("seed seen items: %w", err)
		}
	}

	return feed, nil
}

func (s *FeedService) GetFeed(ctx context.Context, id int64) (models.Feed, error) {
	if id <= 0 {
		return models.Feed{}, fmt.Errorf("feed id must be greater than zero")
	}
	return s.repo.GetFeedByID(ctx, id)
}

func (s *FeedService) FetchLatest(ctx context.Context, id int64) (models.Feed, models.FeedItem, error) {
	feed, err := s.GetFeed(ctx, id)
	if err != nil {
		return models.Feed{}, models.FeedItem{}, err
	}

	items, err := s.fetcher.Fetch(ctx, feed.URL)
	if err != nil {
		return models.Feed{}, models.FeedItem{}, fmt.Errorf("fetch latest item: %w", err)
	}
	for i := range items {
		items[i].FeedID = feed.ID
	}

	item, ok := rss.NewestItem(items)
	if !ok {
		return models.Feed{}, models.FeedItem{}, fmt.Errorf("no entries found")
	}

	return feed, item, nil
}

func (s *FeedService) FetchNewItems(ctx context.Context, feed models.Feed) ([]models.FeedItem, error) {
	items, err := s.fetcher.Fetch(ctx, feed.URL)
	if err != nil {
		return nil, err
	}

	var unseen []models.FeedItem
	for _, item := range items {
		item.FeedID = feed.ID
		seen, err := s.repo.HasSeenItem(ctx, feed.ID, item.ItemKey)
		if err != nil {
			return nil, fmt.Errorf("check item state: %w", err)
		}
		if seen {
			continue
		}
		unseen = append(unseen, item)
	}

	rss.SortOldestFirst(unseen)
	return unseen, nil
}

func (s *FeedService) MarkSeen(ctx context.Context, item models.FeedItem) error {
	return s.repo.MarkSeen(ctx, item)
}

func (s *FeedService) UpdateFeedCheckStatus(ctx context.Context, feedID int64, checkedAt time.Time, successAt *time.Time, lastError *string) error {
	return s.repo.UpdateFeedCheckStatus(ctx, feedID, checkedAt, successAt, lastError)
}

func validateFeedInput(rawURL, rawName string) (string, string, error) {
	feedURL := strings.TrimSpace(rawURL)
	name := strings.TrimSpace(rawName)

	if name == "" {
		return "", "", fmt.Errorf("feed name is required")
	}
	if len([]rune(name)) > maxFeedNameLength {
		return "", "", fmt.Errorf("feed name must be %d characters or fewer", maxFeedNameLength)
	}
	if feedURL == "" {
		return "", "", fmt.Errorf("feed URL is required")
	}

	parsed, err := url.Parse(feedURL)
	if err != nil {
		return "", "", fmt.Errorf("invalid feed URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", "", fmt.Errorf("feed URL must use http or https")
	}
	if parsed.Host == "" {
		return "", "", fmt.Errorf("feed URL host is required")
	}

	return parsed.String(), name, nil
}
