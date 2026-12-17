// Package tggateway stores Telegram Bot API settings and delivers alert
// messages to a user, group, or channel chat.
package tggateway

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

// DefaultBaseURL is the Telegram Bot API origin used when none is configured.
const DefaultBaseURL = "https://api.telegram.org"

const (
	maxTokenLength  = 255
	maxChatIDLength = 190
)

// Settings is the persisted Telegram Bot configuration. Disabled defaults to
// false so zero-value structs with credentials are active unless explicitly
// turned off.
type Settings struct {
	Disabled  bool
	BotToken  string
	ChatID    string
	UpdatedAt *time.Time
}

// IsActive reports whether Telegram delivery is enabled and configured.
func (s Settings) IsActive() bool {
	return !s.Disabled && s.BotToken != "" && s.ChatID != ""
}

// Input is the editable part of the Telegram Bot configuration.
type Input struct {
	Enabled  *bool  `json:"enabled"`
	BotToken string `json:"botToken"`
	ChatID   string `json:"chatId"`
}

// IsEnabled returns true when the payload leaves enabled omitted or true.
func (in Input) IsEnabled() bool {
	return in.Enabled == nil || *in.Enabled
}

// Normalize trims whitespace from user input.
func (in *Input) Normalize() {
	in.BotToken = strings.TrimSpace(in.BotToken)
	in.ChatID = strings.TrimSpace(in.ChatID)
}

type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("telegram settings validation failed on %d field(s)", len(e.Fields))
}

// Validate checks the bot token and target chat ID. When disabled, empty fields
// are allowed so an operator can pause Telegram without providing credentials.
func (in Input) Validate() error {
	fields := make(map[string]string)
	required := in.IsEnabled()

	switch {
	case in.BotToken == "":
		if required {
			fields["botToken"] = "Token bot Telegram wajib diisi."
		}
	case len([]rune(in.BotToken)) > maxTokenLength:
		fields["botToken"] = "Token bot Telegram maksimal 255 karakter."
	case strings.IndexFunc(in.BotToken, unicode.IsSpace) >= 0:
		fields["botToken"] = "Token bot Telegram tidak boleh mengandung spasi."
	case !strings.Contains(in.BotToken, ":"):
		fields["botToken"] = "Format token bot Telegram tidak valid (harus mengandung tanda titik dua)."
	}

	switch {
	case in.ChatID == "":
		if required {
			fields["chatId"] = "Chat ID Telegram wajib diisi."
		}
	case len([]rune(in.ChatID)) > maxChatIDLength:
		fields["chatId"] = "Chat ID Telegram maksimal 190 karakter."
	case !validChatID(in.ChatID):
		fields["chatId"] = "Chat ID harus berupa angka (contoh: -1001234567890) atau username @channel."
	}

	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

func validChatID(value string) bool {
	if strings.HasPrefix(value, "@") {
		rest := value[1:]
		if len(rest) < 3 {
			return false
		}
		for _, r := range rest {
			switch {
			case r >= 'a' && r <= 'z':
			case r >= 'A' && r <= 'Z':
			case r >= '0' && r <= '9':
			case r == '_':
			default:
				return false
			}
		}
		return true
	}

	digits := value
	if strings.HasPrefix(digits, "-") {
		digits = digits[1:]
	}
	if digits == "" {
		return false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// MaskToken hides most of a bot token so the API can confirm it without
// exposing the full credential to the browser.
func MaskToken(token string) string {
	token = strings.TrimSpace(token)
	if token == "" {
		return ""
	}
	runes := []rune(token)
	if len(runes) <= 4 {
		return "••••"
	}
	return "••••" + string(runes[len(runes)-4:])
}
