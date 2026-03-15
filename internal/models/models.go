package models

import (
	"context"
	"time"
)

type Feed struct {
	ID            int64
	Name          string
	URL           string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	LastCheckedAt *time.Time
	LastSuccessAt *time.Time
	LastError     *string
}

type FeedItem struct {
	FeedID      int64
	ItemKey     string
	Title       string
	Link        string
	Summary     string
	PublishedAt *time.Time
}

type Repository interface {
	CreateFeed(ctx context.Context, feed *Feed) error
	UpdateFeed(ctx context.Context, feed *Feed) error
	DeleteFeed(ctx context.Context, id int64) error
	ListFeeds(ctx context.Context) ([]Feed, error)
	GetFeedByID(ctx context.Context, id int64) (Feed, error)
	RecordSeenItems(ctx context.Context, feedID int64, items []FeedItem) error
	HasSeenItem(ctx context.Context, feedID int64, itemKey string) (bool, error)
	MarkSeen(ctx context.Context, item FeedItem) error
	UpdateFeedCheckStatus(ctx context.Context, feedID int64, checkedAt time.Time, successAt *time.Time, lastError *string) error
}
