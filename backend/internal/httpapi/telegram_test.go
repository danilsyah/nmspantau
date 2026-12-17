package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/alert"
	"nmsjaringanku/backend/internal/tggateway"
)

type stubTelegramStore struct {
	settings tggateway.Settings
	saved    *tggateway.Settings
	getErr   error
	saveErr  error
}

func (s *stubTelegramStore) Get(context.Context) (tggateway.Settings, error) {
	return s.settings, s.getErr
}

func (s *stubTelegramStore) Save(_ context.Context, settings tggateway.Settings) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	at := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	settings.UpdatedAt = &at
	s.settings = settings
	saved := settings
	s.saved = &saved
	return nil
}

func newTelegramHandler(store tggateway.Store, notifier *alert.TelegramNotifier) http.Handler {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(&stubStore{}, nil, nil, nil, nil, logger, &stubChecker{}, &stubMikrotikChecker{}).
		WithTelegram(store, notifier).
		Router()
}

func TestGetTelegramSettingsMasksToken(t *testing.T) {
	store := &stubTelegramStore{settings: tggateway.Settings{
		BotToken: "123456:ABCdef7890",
		ChatID:   "-1001234567890",
	}}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/settings/telegram", nil)
	rec := httptest.NewRecorder()
	newTelegramHandler(store, nil).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Data telegramSettingsView `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !payload.Data.HasToken || payload.Data.TokenHint != "••••7890" || !payload.Data.Enabled || !payload.Data.Active {
		t.Fatalf("unexpected settings view: %+v", payload.Data)
	}
	if payload.Data.ChatID != "-1001234567890" {
		t.Fatalf("unexpected chat id: %q", payload.Data.ChatID)
	}
}

func TestUpdateTelegramSettingsKeepsStoredTokenAndTogglesDisabled(t *testing.T) {
	store := &stubTelegramStore{settings: tggateway.Settings{
		BotToken: "123456:stored-token",
		ChatID:   "-100111",
	}}

	body := `{"enabled":false,"botToken":"","chatId":"-100222"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/settings/telegram", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	newTelegramHandler(store, nil).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if store.saved == nil {
		t.Fatal("expected settings to be saved")
	}
	if !store.saved.Disabled || store.saved.BotToken != "123456:stored-token" || store.saved.ChatID != "-100222" {
		t.Fatalf("unexpected saved settings: %+v", store.saved)
	}
}

func TestUpdateTelegramSettingsValidation(t *testing.T) {
	cases := []struct {
		name  string
		body  string
		field string
	}{
		{name: "missing token", body: `{"enabled":true,"botToken":"","chatId":"-100123"}`, field: "botToken"},
		{name: "invalid token", body: `{"enabled":true,"botToken":"nocolon","chatId":"-100123"}`, field: "botToken"},
		{name: "invalid chat id", body: `{"enabled":true,"botToken":"123:abc","chatId":"grup utama"}`, field: "chatId"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &stubTelegramStore{}
			req := httptest.NewRequest(http.MethodPut, "/api/v1/settings/telegram", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			newTelegramHandler(store, nil).ServeHTTP(rec, req)

			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
			}
			var payload struct {
				Error errorBody `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if payload.Error.Fields[tc.field] == "" {
				t.Fatalf("expected field %q, got %+v", tc.field, payload.Error.Fields)
			}
			if store.saved != nil {
				t.Fatal("invalid settings must not be saved")
			}
		})
	}
}

func TestTestTelegramGateway(t *testing.T) {
	var (
		gotPath string
		gotBody struct {
			ChatID string `json:"chat_id"`
			Text   string `json:"text"`
		}
	)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer gateway.Close()

	store := &stubTelegramStore{settings: tggateway.Settings{
		BotToken: "12345:secret",
		ChatID:   "-100999",
	}}
	notifier := alert.NewTelegramNotifier(store, gateway.URL, "", "", time.Second)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/telegram/test", nil)
	rec := httptest.NewRecorder()
	newTelegramHandler(store, notifier).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if gotPath != "/bot12345:secret/sendMessage" || gotBody.ChatID != "-100999" {
		t.Fatalf("unexpected gateway payload: path=%q body=%+v", gotPath, gotBody)
	}
}

func TestTestTelegramGatewayNotConfigured(t *testing.T) {
	store := &stubTelegramStore{}
	notifier := alert.NewTelegramNotifier(store, "http://example.test", "", "", time.Second)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/telegram/test", nil)
	rec := httptest.NewRecorder()
	newTelegramHandler(store, notifier).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
	}
}
