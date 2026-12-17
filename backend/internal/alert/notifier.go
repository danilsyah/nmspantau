package alert

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"nmsjaringanku/backend/internal/appsettings"
	"nmsjaringanku/backend/internal/tggateway"
	"nmsjaringanku/backend/internal/wagateway"
)

// ErrNotConfigured means a notification channel is disabled or missing
// credentials. The alert is still recorded, and delivery is skipped without an
// error.
var ErrNotConfigured = errors.New("notification gateway is not configured")

// Notifier delivers one alert event.
type Notifier interface {
	Send(ctx context.Context, event Event) error
}

type NoopNotifier struct{}

func (NoopNotifier) Send(context.Context, Event) error { return ErrNotConfigured }

// WANotifier resolves the current gateway settings on every send so changes
// made from the dashboard apply without restarting the collector. Values from
// the environment act as a fallback when the dashboard has not configured a
// token or target yet.
type WANotifier struct {
	settings       wagateway.Reader
	brand          appsettings.Reader
	client         *wagateway.Client
	fallbackToken  string
	fallbackTarget string
}

func NewWANotifier(settings wagateway.Reader, endpoint, fallbackToken, fallbackTarget string, timeout time.Duration) *WANotifier {
	return &WANotifier{
		settings:       settings,
		client:         wagateway.NewClient(endpoint, timeout),
		fallbackToken:  strings.TrimSpace(fallbackToken),
		fallbackTarget: strings.TrimSpace(fallbackTarget),
	}
}

func (n *WANotifier) WithBrand(brand appsettings.Reader) *WANotifier {
	n.brand = brand
	return n
}

func (n *WANotifier) Send(ctx context.Context, event Event) error {
	token, target, err := n.resolve(ctx, false)
	if err != nil {
		return err
	}
	if token == "" || target == "" {
		return ErrNotConfigured
	}
	return n.client.Send(ctx, token, target, event.Message)
}

// SendTest delivers a fixed message to the currently configured group. It lets
// the settings page validate the token and group ID before an outage happens.
func (n *WANotifier) SendTest(ctx context.Context) error {
	token, target, err := n.resolve(ctx, true)
	if err != nil {
		return err
	}
	if token == "" || target == "" {
		return ErrNotConfigured
	}
	brand := resolveBrandName(ctx, n.brand)
	message := fmt.Sprintf("✅ [%s] Pesan Uji\n💬 Gateway WhatsApp berhasil terhubung ke grup notifikasi.", brand)
	return n.client.Send(ctx, token, target, message)
}

func (n *WANotifier) resolve(ctx context.Context, ignoreDisabled bool) (string, string, error) {
	token := n.fallbackToken
	target := n.fallbackTarget

	if n.settings != nil {
		settings, err := n.settings.Get(ctx)
		if err != nil {
			return "", "", fmt.Errorf("load whatsapp settings: %w", err)
		}
		if !ignoreDisabled && settings.Disabled {
			return "", "", ErrNotConfigured
		}
		if settings.Token != "" {
			token = settings.Token
		}
		if settings.GroupID != "" {
			target = settings.GroupID
		}
	}

	return strings.TrimSpace(token), strings.TrimSpace(target), nil
}

// TelegramNotifier resolves Telegram Bot settings on every send so changes made
// from the dashboard apply without restarting the collector.
type TelegramNotifier struct {
	settings       tggateway.Reader
	brand          appsettings.Reader
	client         *tggateway.Client
	fallbackToken  string
	fallbackChatID string
}

func NewTelegramNotifier(settings tggateway.Reader, baseURL, fallbackToken, fallbackChatID string, timeout time.Duration) *TelegramNotifier {
	return &TelegramNotifier{
		settings:       settings,
		client:         tggateway.NewClient(baseURL, timeout),
		fallbackToken:  strings.TrimSpace(fallbackToken),
		fallbackChatID: strings.TrimSpace(fallbackChatID),
	}
}

func (n *TelegramNotifier) WithBrand(brand appsettings.Reader) *TelegramNotifier {
	n.brand = brand
	return n
}

func (n *TelegramNotifier) Send(ctx context.Context, event Event) error {
	token, chatID, err := n.resolve(ctx, false)
	if err != nil {
		return err
	}
	if token == "" || chatID == "" {
		return ErrNotConfigured
	}
	return n.client.Send(ctx, token, chatID, event.Message)
}

// SendTest delivers a fixed message to the configured Telegram chat.
func (n *TelegramNotifier) SendTest(ctx context.Context) error {
	token, chatID, err := n.resolve(ctx, true)
	if err != nil {
		return err
	}
	if token == "" || chatID == "" {
		return ErrNotConfigured
	}
	brand := resolveBrandName(ctx, n.brand)
	message := fmt.Sprintf("✅ [%s] Pesan Uji\n✈️ Bot Telegram berhasil terhubung ke chat notifikasi.", brand)
	return n.client.Send(ctx, token, chatID, message)
}

func resolveBrandName(ctx context.Context, reader appsettings.Reader) string {
	if reader == nil {
		return appsettings.DefaultBrandName
	}
	settings, err := reader.Get(ctx)
	if err != nil {
		return appsettings.DefaultBrandName
	}
	return settings.EffectiveBrandName()
}

func (n *TelegramNotifier) resolve(ctx context.Context, ignoreDisabled bool) (string, string, error) {
	token := n.fallbackToken
	chatID := n.fallbackChatID

	if n.settings != nil {
		settings, err := n.settings.Get(ctx)
		if err != nil {
			return "", "", fmt.Errorf("load telegram settings: %w", err)
		}
		if !ignoreDisabled && settings.Disabled {
			return "", "", ErrNotConfigured
		}
		if settings.BotToken != "" {
			token = settings.BotToken
		}
		if settings.ChatID != "" {
			chatID = settings.ChatID
		}
	}

	return strings.TrimSpace(token), strings.TrimSpace(chatID), nil
}
