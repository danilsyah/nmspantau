package tggateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client sends plain-text notifications through the Telegram Bot API
// (POST {BaseURL}/bot{token}/sendMessage).
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func NewClient(baseURL string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		BaseURL: baseURL,
		HTTP:    &http.Client{Timeout: timeout},
	}
}

func (c *Client) Send(ctx context.Context, botToken, chatID, message string) error {
	botToken = strings.TrimSpace(botToken)
	chatID = strings.TrimSpace(chatID)
	if botToken == "" || chatID == "" {
		return errors.New("telegram bot token and chat id are required")
	}

	payload, err := json.Marshal(struct {
		ChatID string `json:"chat_id"`
		Text   string `json:"text"`
	}{
		ChatID: chatID,
		Text:   message,
	})
	if err != nil {
		return fmt.Errorf("marshal telegram payload: %w", err)
	}

	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", strings.TrimRight(c.BaseURL, "/"), botToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build telegram request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	response, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("send telegram request: %w", err)
	}
	defer response.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(response.Body, 2048))
	var apiResp struct {
		OK          *bool  `json:"ok"`
		Description string `json:"description"`
	}
	_ = json.Unmarshal(body, &apiResp)

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		detail := strings.TrimSpace(apiResp.Description)
		if detail == "" {
			detail = strings.TrimSpace(string(body))
		}
		return fmt.Errorf("telegram api status %d: %s", response.StatusCode, detail)
	}

	if apiResp.OK != nil && !*apiResp.OK {
		detail := strings.TrimSpace(apiResp.Description)
		if detail == "" {
			detail = strings.TrimSpace(string(body))
		}
		return fmt.Errorf("telegram api rejected message: %s", detail)
	}
	return nil
}
