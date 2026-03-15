package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const defaultBaseURL = "https://api.telegram.org"

type MessageSender interface {
	SendMessage(ctx context.Context, chatID int64, text string) error
}

type Client struct {
	baseURL    string
	botToken   string
	httpClient *http.Client
}

func NewClient(botToken string, httpClient *http.Client) *Client {
	return &Client{
		baseURL:    defaultBaseURL,
		botToken:   botToken,
		httpClient: httpClient,
	}
}

func (c *Client) SetBaseURL(baseURL string) {
	c.baseURL = strings.TrimRight(baseURL, "/")
}

func (c *Client) SendMessage(ctx context.Context, chatID int64, text string) error {
	payload := map[string]any{
		"chat_id":                  chatID,
		"text":                     text,
		"disable_web_page_preview": false,
	}

	var response apiResponse[struct{}]
	if err := c.doJSON(ctx, http.MethodPost, "sendMessage", payload, &response); err != nil {
		return err
	}
	return nil
}

func (c *Client) GetUpdates(ctx context.Context, offset int, timeout int) ([]Update, error) {
	values := url.Values{}
	values.Set("offset", fmt.Sprintf("%d", offset))
	values.Set("timeout", fmt.Sprintf("%d", timeout))

	var response apiResponse[[]Update]
	if err := c.doJSON(ctx, http.MethodGet, "getUpdates?"+values.Encode(), nil, &response); err != nil {
		return nil, err
	}
	return response.Result, nil
}

func (c *Client) doJSON(ctx context.Context, method string, path string, payload any, target any) error {
	endpoint := fmt.Sprintf("%s/bot%s/%s", c.baseURL, c.botToken, path)

	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("marshal telegram payload: %w", err)
		}
		body = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return fmt.Errorf("create telegram request: %w", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("perform telegram request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= http.StatusBadRequest {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("telegram API returned %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}

	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return fmt.Errorf("decode telegram response: %w", err)
	}

	switch value := target.(type) {
	case *apiResponse[[]Update]:
		if !value.OK {
			return fmt.Errorf("telegram getUpdates failed: %s", value.Description)
		}
	case *apiResponse[struct{}]:
		if !value.OK {
			return fmt.Errorf("telegram sendMessage failed: %s", value.Description)
		}
	}

	return nil
}

type apiResponse[T any] struct {
	OK          bool   `json:"ok"`
	Result      T      `json:"result"`
	Description string `json:"description"`
}

type Update struct {
	UpdateID int      `json:"update_id"`
	Message  *Message `json:"message"`
}

type Message struct {
	MessageID int    `json:"message_id"`
	Text      string `json:"text"`
	Chat      Chat   `json:"chat"`
}

type Chat struct {
	ID int64 `json:"id"`
}
