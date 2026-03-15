package telegram

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"tg-rss-bot/internal/models"
	"tg-rss-bot/internal/service"
	"tg-rss-bot/internal/storage"
	"tg-rss-bot/internal/util"
)

type Bot struct {
	client        *Client
	service       *service.FeedService
	allowedChatID int64
	logger        *log.Logger
}

func NewBot(client *Client, svc *service.FeedService, allowedChatID int64, logger *log.Logger) *Bot {
	return &Bot{
		client:        client,
		service:       svc,
		allowedChatID: allowedChatID,
		logger:        logger,
	}
}

func (b *Bot) Run(ctx context.Context) error {
	offset := 0

	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}

		updates, err := b.client.GetUpdates(ctx, offset, 30)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			b.logger.Printf("telegram polling failed: %v", err)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(2 * time.Second):
			}
			continue
		}

		for _, update := range updates {
			offset = update.UpdateID + 1
			if update.Message == nil {
				continue
			}
			if err := b.handleMessage(ctx, *update.Message); err != nil {
				b.logger.Printf("handle telegram message: %v", err)
			}
		}
	}
}

func (b *Bot) handleMessage(ctx context.Context, msg Message) error {
	if msg.Chat.ID != b.allowedChatID {
		b.logger.Printf("ignored command from unauthorized chat %d", msg.Chat.ID)
		return nil
	}

	if !strings.HasPrefix(strings.TrimSpace(msg.Text), "/") {
		return nil
	}

	command, err := ParseCommand(msg.Text)
	if err != nil {
		text := HelpText()
		if err.Error() != "unknown command" && err.Error() != "not a command" {
			text = err.Error()
		}
		return b.client.SendMessage(ctx, msg.Chat.ID, text)
	}

	switch command.Name {
	case "start", "help":
		return b.client.SendMessage(ctx, msg.Chat.ID, HelpText())
	case "list":
		feeds, err := b.service.ListFeeds(ctx)
		if err != nil {
			return b.replyError(ctx, msg.Chat.ID, err)
		}
		return b.client.SendMessage(ctx, msg.Chat.ID, formatFeedList(feeds))
	case "add":
		feed, err := b.service.AddFeed(ctx, command.FeedURL, command.DisplayName)
		if err != nil {
			return b.replyError(ctx, msg.Chat.ID, err)
		}
		return b.client.SendMessage(ctx, msg.Chat.ID, fmt.Sprintf("Added feed #%d %s", feed.ID, feed.Name))
	case "delete":
		if err := b.service.DeleteFeed(ctx, command.FeedID); err != nil {
			return b.replyError(ctx, msg.Chat.ID, err)
		}
		return b.client.SendMessage(ctx, msg.Chat.ID, fmt.Sprintf("Deleted feed #%d", command.FeedID))
	case "modify":
		feed, err := b.service.ModifyFeed(ctx, command.FeedID, command.FeedURL, command.DisplayName)
		if err != nil {
			return b.replyError(ctx, msg.Chat.ID, err)
		}
		return b.client.SendMessage(ctx, msg.Chat.ID, fmt.Sprintf("Updated feed #%d %s", feed.ID, feed.Name))
	case "latest":
		feed, item, err := b.service.FetchLatest(ctx, command.FeedID)
		if err != nil {
			return b.replyError(ctx, msg.Chat.ID, err)
		}
		return b.client.SendMessage(ctx, msg.Chat.ID, util.FormatNotification(feed.Name, item))
	default:
		return b.client.SendMessage(ctx, msg.Chat.ID, HelpText())
	}
}

func (b *Bot) replyError(ctx context.Context, chatID int64, err error) error {
	message := "Operation failed."
	switch {
	case errors.Is(err, storage.ErrNotFound):
		message = "Feed not found."
	case errors.Is(err, storage.ErrDuplicate):
		message = "That feed URL is already tracked."
	default:
		message = err.Error()
	}
	return b.client.SendMessage(ctx, chatID, message)
}

func formatFeedList(feeds []models.Feed) string {
	if len(feeds) == 0 {
		return "No feeds tracked yet."
	}

	lines := make([]string, 0, len(feeds)*2)
	for _, feed := range feeds {
		lines = append(lines, fmt.Sprintf("#%d %s", feed.ID, feed.Name))
		lines = append(lines, feed.URL)
	}
	return strings.Join(lines, "\n")
}
