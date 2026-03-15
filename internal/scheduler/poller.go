package scheduler

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"tg-rss-bot/internal/service"
	"tg-rss-bot/internal/telegram"
	"tg-rss-bot/internal/util"
)

type Poller struct {
	service     *service.FeedService
	sender      telegram.MessageSender
	chatID      int64
	interval    time.Duration
	concurrency int
	logger      *log.Logger
}

func NewPoller(service *service.FeedService, sender telegram.MessageSender, chatID int64, interval time.Duration, concurrency int, logger *log.Logger) *Poller {
	return &Poller{
		service:     service,
		sender:      sender,
		chatID:      chatID,
		interval:    interval,
		concurrency: concurrency,
		logger:      logger,
	}
}

func (p *Poller) Run(ctx context.Context) {
	p.runCycle(ctx)

	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.runCycle(ctx)
		}
	}
}

func (p *Poller) runCycle(ctx context.Context) {
	startedAt := time.Now()
	feeds, err := p.service.ListFeeds(ctx)
	if err != nil {
		p.logger.Printf("poll cycle failed to list feeds: %v", err)
		return
	}
	if len(feeds) == 0 {
		return
	}

	semaphore := make(chan struct{}, p.concurrency)
	var wg sync.WaitGroup
	var sentCount int64

	for _, feed := range feeds {
		feed := feed
		wg.Add(1)
		go func() {
			defer wg.Done()

			select {
			case semaphore <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-semaphore }()

			checkedAt := time.Now().UTC()
			items, err := p.service.FetchNewItems(ctx, feed)
			if err != nil {
				message := err.Error()
				if updateErr := p.service.UpdateFeedCheckStatus(ctx, feed.ID, checkedAt, nil, &message); updateErr != nil {
					p.logger.Printf("update feed error status for #%d: %v", feed.ID, updateErr)
				}
				p.logger.Printf("poll feed #%d failed: %v", feed.ID, err)
				return
			}

			for _, item := range items {
				if err := p.sender.SendMessage(ctx, p.chatID, util.FormatNotification(feed.Name, item)); err != nil {
					p.logger.Printf("send message for feed #%d failed: %v", feed.ID, err)
					continue
				}
				if err := p.service.MarkSeen(ctx, item); err != nil {
					p.logger.Printf("mark seen for feed #%d item %q failed: %v", feed.ID, item.ItemKey, err)
					continue
				}
				atomic.AddInt64(&sentCount, 1)
			}

			successAt := time.Now().UTC()
			if err := p.service.UpdateFeedCheckStatus(ctx, feed.ID, checkedAt, &successAt, nil); err != nil {
				p.logger.Printf("update feed success status for #%d failed: %v", feed.ID, err)
			}
		}()
	}

	wg.Wait()
	p.logger.Printf("poll cycle finished in %s, feeds=%d, sent=%d", time.Since(startedAt).Round(time.Millisecond), len(feeds), atomic.LoadInt64(&sentCount))
}
