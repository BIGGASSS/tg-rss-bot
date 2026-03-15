# tg-rss-bot

Telegram bot in Go that tracks RSS/Atom feeds, posts new entries into one configured Telegram chat, and lets that chat manage the feed list with bot commands.

## Features

- `/add <feed_url> | <display_name>`
- `/delete <feed_id>`
- `/list`
- `/modify <feed_id> | <feed_url> | <display_name>`
- `/latest <feed_id>`
- `/help`

The bot:

- accepts commands only from one configured Telegram chat ID,
- stores feeds and seen-item history in SQLite,
- polls feeds on one global interval,
- seeds existing entries as seen when a feed is first added or its URL changes,
- posts source, title, summary excerpt, and link for each new item.

## Configuration

Environment variables:

- `TELEGRAM_BOT_TOKEN` required
- `TELEGRAM_ALLOWED_CHAT_ID` required
- `DATABASE_PATH` optional, default `./rssbot.db`
- `POLL_INTERVAL` optional, default `5m`
- `HTTP_TIMEOUT` optional, default `15s`
- `FETCH_CONCURRENCY` optional, default `4`
- `USER_AGENT` optional, default `tg-rss-bot/1.0`

Example:

```bash
export TELEGRAM_BOT_TOKEN="123456:telegram-token"
export TELEGRAM_ALLOWED_CHAT_ID="123456789"
export DATABASE_PATH="./rssbot.db"
export POLL_INTERVAL="5m"
export HTTP_TIMEOUT="15s"
export FETCH_CONCURRENCY="4"
export USER_AGENT="tg-rss-bot/1.0"
```

## Run

```bash
go run ./cmd/bot
```

## Notes

- Telegram delivery uses long polling.
- `/latest <feed_id>` fetches the feed live and can resend an item that was already auto-posted.
- RSS parsing supports both RSS and Atom through `github.com/mmcdole/gofeed`.
