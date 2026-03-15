package telegram

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type Command struct {
	Name        string
	FeedID      int64
	FeedURL     string
	DisplayName string
}

func ParseCommand(text string) (Command, error) {
	line := strings.TrimSpace(text)
	if line == "" || !strings.HasPrefix(line, "/") {
		return Command{}, fmt.Errorf("not a command")
	}

	commandToken, rest, _ := strings.Cut(line, " ")
	commandName := strings.TrimPrefix(commandToken, "/")
	if botSuffix := strings.Index(commandName, "@"); botSuffix >= 0 {
		commandName = commandName[:botSuffix]
	}
	commandName = strings.ToLower(strings.TrimSpace(commandName))
	rest = strings.TrimSpace(rest)

	switch commandName {
	case "start", "help", "list":
		if rest != "" {
			return Command{}, usageError(commandName)
		}
		return Command{Name: commandName}, nil
	case "delete", "latest":
		id, err := strconv.ParseInt(rest, 10, 64)
		if err != nil || id <= 0 {
			return Command{}, usageError(commandName)
		}
		return Command{Name: commandName, FeedID: id}, nil
	case "add":
		parts := splitPipedArgs(rest, 2)
		if len(parts) != 2 {
			return Command{}, usageError(commandName)
		}
		return Command{Name: commandName, FeedURL: parts[0], DisplayName: parts[1]}, nil
	case "modify":
		parts := splitPipedArgs(rest, 3)
		if len(parts) != 3 {
			return Command{}, usageError(commandName)
		}
		id, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || id <= 0 {
			return Command{}, usageError(commandName)
		}
		return Command{Name: commandName, FeedID: id, FeedURL: parts[1], DisplayName: parts[2]}, nil
	default:
		return Command{}, fmt.Errorf("unknown command")
	}
}

func HelpText() string {
	return strings.Join([]string{
		"Available commands:",
		"/add <feed_url> | <display_name>",
		"/delete <feed_id>",
		"/list",
		"/modify <feed_id> | <feed_url> | <display_name>",
		"/latest <feed_id>",
		"/help",
	}, "\n")
}

func usageError(command string) error {
	usages := map[string]string{
		"add":    "usage: /add <feed_url> | <display_name>",
		"delete": "usage: /delete <feed_id>",
		"list":   "usage: /list",
		"modify": "usage: /modify <feed_id> | <feed_url> | <display_name>",
		"latest": "usage: /latest <feed_id>",
		"start":  "usage: /start",
		"help":   "usage: /help",
	}
	return errors.New(usages[command])
}

func splitPipedArgs(input string, expected int) []string {
	if input == "" {
		return nil
	}
	parts := strings.Split(input, "|")
	if len(parts) != expected {
		return nil
	}

	result := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			return nil
		}
		result = append(result, trimmed)
	}
	return result
}
