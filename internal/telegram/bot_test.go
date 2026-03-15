package telegram

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestHandleMessageIgnoresUnauthorizedChat(t *testing.T) {
	t.Parallel()

	var callCount int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&callCount, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"result":{}}`)
	}))
	defer server.Close()

	client := NewClient("token", server.Client())
	client.SetBaseURL(server.URL)

	bot := NewBot(client, nil, 12345, log.New(io.Discard, "", 0))
	err := bot.handleMessage(context.Background(), Message{
		Text: "/help",
		Chat: Chat{ID: 99999},
	})
	if err != nil {
		t.Fatalf("handleMessage returned error: %v", err)
	}
	if got := atomic.LoadInt32(&callCount); got != 0 {
		t.Fatalf("expected no telegram API calls, got %d", got)
	}
}
