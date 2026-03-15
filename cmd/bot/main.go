package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"tg-rss-bot/internal/config"
	"tg-rss-bot/internal/rss"
	"tg-rss-bot/internal/scheduler"
	"tg-rss-bot/internal/service"
	"tg-rss-bot/internal/storage"
	"tg-rss-bot/internal/telegram"
)

func main() {
	logger := log.New(os.Stdout, "", log.LstdFlags|log.LUTC)

	cfg, err := config.Load()
	if err != nil {
		logger.Fatalf("load config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	repo, err := storage.NewSQLiteRepository(ctx, cfg.DatabasePath)
	if err != nil {
		logger.Fatalf("open repository: %v", err)
	}
	defer repo.Close()

	fetchHTTPClient := &http.Client{Timeout: cfg.HTTPTimeout}
	telegramHTTPClient := &http.Client{Timeout: 35 * time.Second}

	fetcher := rss.NewFetcher(fetchHTTPClient, cfg.UserAgent)
	feedService := service.NewFeedService(repo, fetcher)
	telegramClient := telegram.NewClient(cfg.TelegramBotToken, telegramHTTPClient)
	poller := scheduler.NewPoller(feedService, telegramClient, cfg.AllowedChatID, cfg.PollInterval, cfg.FetchConcurrency, logger)
	bot := telegram.NewBot(telegramClient, feedService, cfg.AllowedChatID, logger)

	logger.Printf("starting bot with database=%s poll_interval=%s fetch_concurrency=%d allowed_chat_id=%d", cfg.DatabasePath, cfg.PollInterval, cfg.FetchConcurrency, cfg.AllowedChatID)

	go poller.Run(ctx)

	if err := bot.Run(ctx); err != nil {
		logger.Fatalf("run bot: %v", err)
	}
}
