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

	"nmsjaringanku/backend/internal/appsettings"
)

type stubAppSettingsStore struct {
	settings appsettings.Settings
	saved    *appsettings.Settings
}

func (s *stubAppSettingsStore) Get(context.Context) (appsettings.Settings, error) {
	return s.settings, nil
}

func (s *stubAppSettingsStore) Save(_ context.Context, settings appsettings.Settings) error {
	at := time.Date(2026, 12, 17, 6, 0, 0, 0, time.UTC)
	settings.UpdatedAt = &at
	s.settings = settings
	copied := settings
	s.saved = &copied
	return nil
}

func newBrandingHandler(store appsettings.Store) http.Handler {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(&stubStore{}, nil, nil, nil, nil, logger, &stubChecker{}, &stubMikrotikChecker{}).
		WithAppSettings(store).
		Router()
}

func TestGetAndUpdateBrandingSettings(t *testing.T) {
	store := &stubAppSettingsStore{}
	handler := newBrandingHandler(store)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/settings/branding", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var got struct {
		Data brandingSettingsView `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Data.BrandName != appsettings.DefaultBrandName {
		t.Fatalf("expected default brand %q, got %q", appsettings.DefaultBrandName, got.Data.BrandName)
	}

	putReq := httptest.NewRequest(http.MethodPut, "/api/v1/settings/branding", strings.NewReader(`{"brandName":"  Berkah WiFi  "}`))
	putReq.Header.Set("Content-Type", "application/json")
	putRec := httptest.NewRecorder()
	handler.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", putRec.Code, putRec.Body.String())
	}
	if store.saved == nil || store.saved.BrandName != "Berkah WiFi" {
		t.Fatalf("expected saved brand Berkah WiFi, got %+v", store.saved)
	}
}

func TestUpdateBrandingSettingsValidation(t *testing.T) {
	store := &stubAppSettingsStore{}
	handler := newBrandingHandler(store)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/settings/branding", strings.NewReader(`{"brandName":"X"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
	}
}
