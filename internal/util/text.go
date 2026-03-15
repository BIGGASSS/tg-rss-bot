package util

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"tg-rss-bot/internal/models"
)

var (
	tagPattern        = regexp.MustCompile(`(?s)<[^>]*>`)
	whitespacePattern = regexp.MustCompile(`\s+`)
)

func StripHTML(input string) string {
	cleaned := tagPattern.ReplaceAllString(input, " ")
	cleaned = html.UnescapeString(cleaned)
	cleaned = whitespacePattern.ReplaceAllString(cleaned, " ")
	return strings.TrimSpace(cleaned)
}

func TruncateRunes(input string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if utf8.RuneCountInString(input) <= limit {
		return input
	}

	runes := []rune(input)
	if limit <= 1 {
		return string(runes[:limit])
	}
	return strings.TrimSpace(string(runes[:limit-1])) + "…"
}

func SummaryExcerpt(input string, limit int) string {
	if limit <= 0 {
		return ""
	}
	return TruncateRunes(StripHTML(input), limit)
}

func FormatNotification(feedName string, item models.FeedItem) string {
	lines := []string{fmt.Sprintf("[%s]", feedName)}

	title := strings.TrimSpace(item.Title)
	if title == "" {
		title = fallbackTitle(item.Link)
	}
	lines = append(lines, title)

	if summary := SummaryExcerpt(item.Summary, 400); summary != "" {
		lines = append(lines, summary)
	}

	link := strings.TrimSpace(item.Link)
	if link != "" {
		lines = append(lines, link)
	}

	return strings.Join(lines, "\n")
}

func fallbackTitle(link string) string {
	if strings.TrimSpace(link) == "" {
		return "Untitled item"
	}
	parsed, err := url.Parse(link)
	if err != nil || parsed.Host == "" {
		return "Untitled item"
	}
	return parsed.Host
}
