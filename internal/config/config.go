package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultDatabasePath = "./rssbot.db"
	defaultPollInterval = 5 * time.Minute
	defaultHTTPTimeout  = 15 * time.Second
	defaultFetchWorkers = 4
	defaultUserAgent    = "tg-rss-bot/1.0"
)

type Config struct {
	TelegramBotToken string
	AllowedChatID    int64
	DatabasePath     string
	PollInterval     time.Duration
	HTTPTimeout      time.Duration
	FetchConcurrency int
	UserAgent        string
}

func Load() (Config, error) {
	cfg := Config{
		DatabasePath:     defaultDatabasePath,
		PollInterval:     defaultPollInterval,
		HTTPTimeout:      defaultHTTPTimeout,
		FetchConcurrency: defaultFetchWorkers,
		UserAgent:        defaultUserAgent,
	}

	cfg.TelegramBotToken = strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN"))
	if cfg.TelegramBotToken == "" {
		return Config{}, errors.New("TELEGRAM_BOT_TOKEN is required")
	}

	chatIDRaw := strings.TrimSpace(os.Getenv("TELEGRAM_ALLOWED_CHAT_ID"))
	if chatIDRaw == "" {
		return Config{}, errors.New("TELEGRAM_ALLOWED_CHAT_ID is required")
	}
	chatID, err := strconv.ParseInt(chatIDRaw, 10, 64)
	if err != nil {
		return Config{}, fmt.Errorf("parse TELEGRAM_ALLOWED_CHAT_ID: %w", err)
	}
	cfg.AllowedChatID = chatID

	if raw := strings.TrimSpace(os.Getenv("DATABASE_PATH")); raw != "" {
		cfg.DatabasePath = raw
	}

	if raw := strings.TrimSpace(os.Getenv("POLL_INTERVAL")); raw != "" {
		value, err := time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("parse POLL_INTERVAL: %w", err)
		}
		cfg.PollInterval = value
	}

	if raw := strings.TrimSpace(os.Getenv("HTTP_TIMEOUT")); raw != "" {
		value, err := time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("parse HTTP_TIMEOUT: %w", err)
		}
		cfg.HTTPTimeout = value
	}

	if raw := strings.TrimSpace(os.Getenv("FETCH_CONCURRENCY")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil {
			return Config{}, fmt.Errorf("parse FETCH_CONCURRENCY: %w", err)
		}
		cfg.FetchConcurrency = value
	}

	if raw := strings.TrimSpace(os.Getenv("USER_AGENT")); raw != "" {
		cfg.UserAgent = raw
	}

	if cfg.AllowedChatID == 0 {
		return Config{}, errors.New("TELEGRAM_ALLOWED_CHAT_ID must not be zero")
	}
	if cfg.PollInterval <= 0 {
		return Config{}, errors.New("POLL_INTERVAL must be greater than zero")
	}
	if cfg.HTTPTimeout <= 0 {
		return Config{}, errors.New("HTTP_TIMEOUT must be greater than zero")
	}
	if cfg.FetchConcurrency <= 0 {
		return Config{}, errors.New("FETCH_CONCURRENCY must be greater than zero")
	}
	if cfg.UserAgent == "" {
		return Config{}, errors.New("USER_AGENT must not be empty")
	}

	return cfg, nil
}
