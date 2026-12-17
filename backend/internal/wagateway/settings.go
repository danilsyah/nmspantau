// Package wagateway stores Fonnte-compatible WhatsApp gateway settings and
// delivers messages to a phone number or group target.
package wagateway

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

// DefaultEndpoint is the Fonnte send endpoint used when none is configured.
const DefaultEndpoint = "https://api.fonnte.com/send"

const (
	maxTokenLength   = 255
	maxGroupIDLength = 190
)

// Settings is the persisted gateway configuration. An empty token or group ID
// means the dashboard has not configured that field yet. Disabled defaults to
// false so zero-value structs with credentials remain active unless turned off.
type Settings struct {
	Disabled  bool
	Token     string
	GroupID   string
	UpdatedAt *time.Time
}

// IsActive reports whether WhatsApp delivery is enabled and configured.
func (s Settings) IsActive() bool {
	return !s.Disabled && s.Token != "" && s.GroupID != ""
}

// Input is the editable part of the gateway configuration.
type Input struct {
	Enabled *bool  `json:"enabled"`
	Token   string `json:"token"`
	GroupID string `json:"groupId"`
}

// IsEnabled returns true when the payload leaves enabled omitted or true.
func (in Input) IsEnabled() bool {
	return in.Enabled == nil || *in.Enabled
}

// Normalize trims whitespace from user input.
func (in *Input) Normalize() {
	in.Token = strings.TrimSpace(in.Token)
	in.GroupID = strings.TrimSpace(in.GroupID)
}

type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("whatsapp settings validation failed on %d field(s)", len(e.Fields))
}

// Validate checks the gateway token and group target. Token may be empty only
// when the caller explicitly preserves an existing stored token or disables WA.
func (in Input) Validate() error {
	fields := make(map[string]string)
	required := in.IsEnabled()

	switch {
	case in.Token == "":
		if required {
			fields["token"] = "Token Fonnte wajib diisi."
		}
	case len([]rune(in.Token)) > maxTokenLength:
		fields["token"] = "Token Fonnte maksimal 255 karakter."
	case strings.IndexFunc(in.Token, unicode.IsSpace) >= 0:
		fields["token"] = "Token Fonnte tidak boleh mengandung spasi."
	}

	switch {
	case in.GroupID == "":
		if required {
			fields["groupId"] = "ID grup WhatsApp wajib diisi."
		}
	case len([]rune(in.GroupID)) > maxGroupIDLength:
		fields["groupId"] = "ID grup WhatsApp maksimal 190 karakter."
	case !validGroupID(in.GroupID):
		fields["groupId"] = "ID grup hanya boleh berisi huruf, angka, @, titik, garis bawah, atau tanda hubung."
	}

	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

func validGroupID(value string) bool {
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '@', r == '.', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}

// MaskToken hides most of a token so the API can confirm it without exposing
// the full credential to the browser.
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
