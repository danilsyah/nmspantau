package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/alert"
	"nmsjaringanku/backend/internal/wagateway"
)

type stubWhatsAppStore struct {
	settings wagateway.Settings
	saved    *wagateway.Settings
	getErr   error
	saveErr  error
}

func (s *stubWhatsAppStore) Get(context.Context) (wagateway.Settings, error) {
	return s.settings, s.getErr
}

func (s *stubWhatsAppStore) Save(_ context.Context, settings wagateway.Settings) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	at := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	settings.UpdatedAt = &at
	s.settings = settings
	saved := settings
	s.saved = &saved
	return nil
}

func newWhatsAppHandler(store wagateway.Store, notifier *alert.WANotifier) http.Handler {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(&stubStore{}, nil, nil, nil, nil, logger, &stubChecker{}, &stubMikrotikChecker{}).
		WithWhatsApp(store, notifier).
		Router()
}

func TestGetWhatsAppSettingsMasksToken(t *testing.T) {
	store := &stubWhatsAppStore{settings: wagateway.Settings{
		Token:   "secret-token-3456",
		GroupID: "120363000000000000@g.us",
	}}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/settings/whatsapp", nil)
	rec := httptest.NewRecorder()
	newWhatsAppHandler(store, nil).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Data whatsappSettingsView `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !payload.Data.HasToken || payload.Data.TokenHint != "••••3456" || !payload.Data.Enabled {
		t.Fatalf("unexpected settings view: %+v", payload.Data)
	}
	if payload.Data.GroupID != "120363000000000000@g.us" {
		t.Fatalf("unexpected group id: %q", payload.Data.GroupID)
	}
}

func TestUpdateWhatsAppSettingsKeepsStoredToken(t *testing.T) {
	store := &stubWhatsAppStore{settings: wagateway.Settings{
		Token:   "stored-token",
		GroupID: "old-group@g.us",
	}}

	body := `{"token":"","groupId":"120363000000000000@g.us"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/settings/whatsapp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	newWhatsAppHandler(store, nil).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if store.saved == nil {
		t.Fatal("expected settings to be saved")
	}
	if store.saved.Token != "stored-token" || store.saved.GroupID != "120363000000000000@g.us" {
		t.Fatalf("unexpected saved settings: %+v", store.saved)
	}
}

func TestUpdateWhatsAppSettingsValidation(t *testing.T) {
	cases := []struct {
		name  string
		body  string
		field string
	}{
		{name: "missing token", body: `{"token":"","groupId":"120363@g.us"}`, field: "token"},
		{name: "invalid group", body: `{"token":"token","groupId":"grup utama"}`, field: "groupId"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &stubWhatsAppStore{}
			req := httptest.NewRequest(http.MethodPut, "/api/v1/settings/whatsapp", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			newWhatsAppHandler(store, nil).ServeHTTP(rec, req)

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

func TestTestWhatsAppGateway(t *testing.T) {
	var (
		gotToken  string
		gotTarget string
	)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		values, _ := url.ParseQuery(string(body))
		gotTarget = values.Get("target")
		w.WriteHeader(http.StatusOK)
	}))
	defer gateway.Close()

	store := &stubWhatsAppStore{settings: wagateway.Settings{
		Token:   "secret",
		GroupID: "120363000000000000@g.us",
	}}
	notifier := alert.NewWANotifier(store, gateway.URL, "", "", time.Second)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/whatsapp/test", nil)
	rec := httptest.NewRecorder()
	newWhatsAppHandler(store, notifier).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if gotToken != "secret" || gotTarget != "120363000000000000@g.us" {
		t.Fatalf("unexpected gateway payload: token=%q target=%q", gotToken, gotTarget)
	}
}

func TestTestWhatsAppGatewayNotConfigured(t *testing.T) {
	store := &stubWhatsAppStore{}
	notifier := alert.NewWANotifier(store, "http://example.test", "", "", time.Second)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/whatsapp/test", nil)
	rec := httptest.NewRecorder()
	newWhatsAppHandler(store, notifier).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
	}
}
