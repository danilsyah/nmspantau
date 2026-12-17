package tggateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func boolPtr(v bool) *bool { return &v }

func TestInputValidate(t *testing.T) {
	validCases := []Input{
		{BotToken: "123456:ABC-DEF1234", ChatID: "-1001234567890"},
		{BotToken: "123456:ABC-DEF1234", ChatID: "987654321"},
		{BotToken: "123456:ABC-DEF1234", ChatID: "@rtrwnet_alerts"},
		{Enabled: boolPtr(false)},
	}
	for _, input := range validCases {
		if err := input.Validate(); err != nil {
			t.Fatalf("expected valid input %+v, got %v", input, err)
		}
	}

	invalidCases := []struct {
		name  string
		input Input
		field string
	}{
		{name: "missing token", input: Input{ChatID: "-100123"}, field: "botToken"},
		{name: "token without colon", input: Input{BotToken: "notatoken", ChatID: "-100123"}, field: "botToken"},
		{name: "token with space", input: Input{BotToken: "123:bad token", ChatID: "-100123"}, field: "botToken"},
		{name: "missing chat id", input: Input{BotToken: "123:abc"}, field: "chatId"},
		{name: "invalid chat id", input: Input{BotToken: "123:abc", ChatID: "grup utama"}, field: "chatId"},
		{name: "short channel handle", input: Input{BotToken: "123:abc", ChatID: "@ab"}, field: "chatId"},
		{name: "disabled with invalid chat id", input: Input{Enabled: boolPtr(false), ChatID: "bad chat"}, field: "chatId"},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.input.Validate()
			var validationErr *ValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected ValidationError, got %v", err)
			}
			if validationErr.Fields[tc.field] == "" {
				t.Fatalf("expected field %q in %+v", tc.field, validationErr.Fields)
			}
		})
	}
}

func TestMaskToken(t *testing.T) {
	cases := map[string]string{
		"":              "",
		"1234":          "••••",
		"123456:XYZ789": "••••Z789",
	}
	for input, want := range cases {
		if got := MaskToken(input); got != want {
			t.Fatalf("MaskToken(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestClientSend(t *testing.T) {
	var (
		gotPath string
		gotBody struct {
			ChatID string `json:"chat_id"`
			Text   string `json:"text"`
		}
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, time.Second)
	if err := client.Send(context.Background(), "12345:secret", "-100999", "halo telegram"); err != nil {
		t.Fatalf("send message: %v", err)
	}
	if gotPath != "/bot12345:secret/sendMessage" {
		t.Fatalf("unexpected path: %q", gotPath)
	}
	if gotBody.ChatID != "-100999" || gotBody.Text != "halo telegram" {
		t.Fatalf("unexpected payload: %+v", gotBody)
	}
}

func TestClientReportsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"ok":false,"description":"Bad Request: chat not found"}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, time.Second)
	err := client.Send(context.Background(), "12345:secret", "-100999", "halo")
	if err == nil || !strings.Contains(err.Error(), "chat not found") {
		t.Fatalf("expected telegram error description, got %v", err)
	}
}

func TestClientReportsRejectionOn200(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":false,"description":"Forbidden: bot was blocked"}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, time.Second)
	err := client.Send(context.Background(), "12345:secret", "-100999", "halo")
	if err == nil || !strings.Contains(err.Error(), "bot was blocked") {
		t.Fatalf("expected rejection error, got %v", err)
	}
}

func TestNewClientUsesDefaultBaseURL(t *testing.T) {
	if got := NewClient("", time.Second).BaseURL; got != DefaultBaseURL {
		t.Fatalf("baseURL = %q, want %q", got, DefaultBaseURL)
	}
}
