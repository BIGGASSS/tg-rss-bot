package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"tg-rss-bot/internal/models"
)

var (
	ErrNotFound  = errors.New("feed not found")
	ErrDuplicate = errors.New("feed already exists")
)

type SQLiteRepository struct {
	db *sql.DB
}

func NewSQLiteRepository(ctx context.Context, path string) (*SQLiteRepository, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}

	repo := &SQLiteRepository{db: db}
	if err := repo.init(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}

	return repo, nil
}

func (r *SQLiteRepository) Close() error {
	return r.db.Close()
}

func (r *SQLiteRepository) init(ctx context.Context) error {
	statements := []string{
		`PRAGMA foreign_keys = ON;`,
		`CREATE TABLE IF NOT EXISTS feeds (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			url TEXT NOT NULL UNIQUE,
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL,
			last_checked_at DATETIME NULL,
			last_success_at DATETIME NULL,
			last_error TEXT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS sent_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			feed_id INTEGER NOT NULL,
			item_key TEXT NOT NULL,
			published_at DATETIME NULL,
			seen_at DATETIME NOT NULL,
			FOREIGN KEY(feed_id) REFERENCES feeds(id) ON DELETE CASCADE,
			UNIQUE(feed_id, item_key)
		);`,
		`CREATE INDEX IF NOT EXISTS sent_items_feed_id_idx ON sent_items(feed_id);`,
		`CREATE INDEX IF NOT EXISTS feeds_last_checked_idx ON feeds(last_checked_at);`,
	}

	for _, stmt := range statements {
		if _, err := r.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("initialize database: %w", err)
		}
	}

	return nil
}

func (r *SQLiteRepository) CreateFeed(ctx context.Context, feed *models.Feed) error {
	now := time.Now().UTC()
	if feed.CreatedAt.IsZero() {
		feed.CreatedAt = now
	}
	feed.UpdatedAt = now

	result, err := r.db.ExecContext(
		ctx,
		`INSERT INTO feeds (name, url, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		feed.Name,
		feed.URL,
		feed.CreatedAt,
		feed.UpdatedAt,
	)
	if err != nil {
		return classifyError(err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return fmt.Errorf("retrieve feed id: %w", err)
	}
	feed.ID = id
	return nil
}

func (r *SQLiteRepository) UpdateFeed(ctx context.Context, feed *models.Feed) error {
	feed.UpdatedAt = time.Now().UTC()
	result, err := r.db.ExecContext(
		ctx,
		`UPDATE feeds SET name = ?, url = ?, updated_at = ? WHERE id = ?`,
		feed.Name,
		feed.URL,
		feed.UpdatedAt,
		feed.ID,
	)
	if err != nil {
		return classifyError(err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read affected rows: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *SQLiteRepository) DeleteFeed(ctx context.Context, id int64) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM feeds WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete feed: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read affected rows: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *SQLiteRepository) ListFeeds(ctx context.Context) ([]models.Feed, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name, url, created_at, updated_at, last_checked_at, last_success_at, last_error FROM feeds ORDER BY id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list feeds: %w", err)
	}
	defer rows.Close()

	var feeds []models.Feed
	for rows.Next() {
		feed, err := scanFeed(rows)
		if err != nil {
			return nil, err
		}
		feeds = append(feeds, feed)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate feeds: %w", err)
	}
	return feeds, nil
}

func (r *SQLiteRepository) GetFeedByID(ctx context.Context, id int64) (models.Feed, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, name, url, created_at, updated_at, last_checked_at, last_success_at, last_error FROM feeds WHERE id = ?`, id)
	feed, err := scanFeed(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.Feed{}, ErrNotFound
		}
		return models.Feed{}, err
	}
	return feed, nil
}

func (r *SQLiteRepository) RecordSeenItems(ctx context.Context, feedID int64, items []models.FeedItem) error {
	if len(items) == 0 {
		return nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin seed transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO sent_items (feed_id, item_key, published_at, seen_at) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare seed statement: %w", err)
	}
	defer stmt.Close()

	seenAt := time.Now().UTC()
	for _, item := range items {
		if _, err := stmt.ExecContext(ctx, feedID, item.ItemKey, item.PublishedAt, seenAt); err != nil {
			return fmt.Errorf("seed seen item: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit seed transaction: %w", err)
	}
	return nil
}

func (r *SQLiteRepository) HasSeenItem(ctx context.Context, feedID int64, itemKey string) (bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT 1 FROM sent_items WHERE feed_id = ? AND item_key = ? LIMIT 1`, feedID, itemKey)
	var marker int
	err := row.Scan(&marker)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return false, fmt.Errorf("check seen item: %w", err)
}

func (r *SQLiteRepository) MarkSeen(ctx context.Context, item models.FeedItem) error {
	_, err := r.db.ExecContext(
		ctx,
		`INSERT OR IGNORE INTO sent_items (feed_id, item_key, published_at, seen_at) VALUES (?, ?, ?, ?)`,
		item.FeedID,
		item.ItemKey,
		item.PublishedAt,
		time.Now().UTC(),
	)
	if err != nil {
		return fmt.Errorf("mark item seen: %w", err)
	}
	return nil
}

func (r *SQLiteRepository) UpdateFeedCheckStatus(ctx context.Context, feedID int64, checkedAt time.Time, successAt *time.Time, lastError *string) error {
	if successAt != nil {
		_, err := r.db.ExecContext(
			ctx,
			`UPDATE feeds SET last_checked_at = ?, last_success_at = ?, last_error = ? WHERE id = ?`,
			checkedAt,
			successAt,
			lastError,
			feedID,
		)
		if err != nil {
			return fmt.Errorf("update feed status: %w", err)
		}
		return nil
	}

	_, err := r.db.ExecContext(
		ctx,
		`UPDATE feeds SET last_checked_at = ?, last_error = ? WHERE id = ?`,
		checkedAt,
		lastError,
		feedID,
	)
	if err != nil {
		return fmt.Errorf("update feed status: %w", err)
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanFeed(s scanner) (models.Feed, error) {
	var (
		feed          models.Feed
		lastCheckedAt sql.NullTime
		lastSuccessAt sql.NullTime
		lastError     sql.NullString
	)

	err := s.Scan(
		&feed.ID,
		&feed.Name,
		&feed.URL,
		&feed.CreatedAt,
		&feed.UpdatedAt,
		&lastCheckedAt,
		&lastSuccessAt,
		&lastError,
	)
	if err != nil {
		return models.Feed{}, err
	}

	if lastCheckedAt.Valid {
		value := lastCheckedAt.Time.UTC()
		feed.LastCheckedAt = &value
	}
	if lastSuccessAt.Valid {
		value := lastSuccessAt.Time.UTC()
		feed.LastSuccessAt = &value
	}
	if lastError.Valid {
		value := lastError.String
		feed.LastError = &value
	}

	return feed, nil
}

func classifyError(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrDuplicate
	}
	return err
}
