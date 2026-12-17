package wagateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client posts form-encoded messages to a Fonnte-compatible gateway. Group
// targets use the group ID as the target value, exactly like a phone number.
type Client struct {
	Endpoint string
	HTTP     *http.Client
}

func NewClient(endpoint string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	return &Client{
		Endpoint: endpoint,
		HTTP:     &http.Client{Timeout: timeout},
	}
}

func (c *Client) Send(ctx context.Context, token, target, message string) error {
	token = strings.TrimSpace(token)
	target = strings.TrimSpace(target)
	if token == "" || target == "" {
		return errors.New("whatsapp token and target are required")
	}

	form := url.Values{
		"target":  {target},
		"message": {message},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("build whatsapp request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", token)

	response, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("send whatsapp request: %w", err)
	}
	defer response.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(response.Body, 2048))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("whatsapp gateway status %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}

	// Fonnte can return HTTP 200 with {"status":false,"reason":"..."} when the
	// token or target is invalid. Treat that as a failed delivery.
	var result struct {
		Status *bool  `json:"status"`
		Reason string `json:"reason"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(body, &result); err == nil && result.Status != nil && !*result.Status {
		reason := strings.TrimSpace(result.Reason)
		if reason == "" {
			reason = strings.TrimSpace(result.Detail)
		}
		if reason == "" {
			reason = strings.TrimSpace(string(body))
		}
		return fmt.Errorf("whatsapp gateway rejected message: %s", reason)
	}
	return nil
}
