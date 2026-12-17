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

func TestGetAndUpdateAppSettings(t *testing.T) {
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
	if got.Data.AppName != appsettings.DefaultAppName {
		t.Fatalf("expected default app name %q, got %q", appsettings.DefaultAppName, got.Data.AppName)
	}
	if got.Data.BrandName != appsettings.DefaultBrandName {
		t.Fatalf("expected default brand %q, got %q", appsettings.DefaultBrandName, got.Data.BrandName)
	}

	putReq := httptest.NewRequest(
		http.MethodPut,
		"/api/v1/settings/branding",
		strings.NewReader(`{"appName":"  NMS Warga  ","brandName":"  Berkah WiFi  "}`),
	)
	putReq.Header.Set("Content-Type", "application/json")
	putRec := httptest.NewRecorder()
	handler.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", putRec.Code, putRec.Body.String())
	}
	if store.saved == nil || store.saved.AppName != "NMS Warga" || store.saved.BrandName != "Berkah WiFi" {
		t.Fatalf("expected saved names, got %+v", store.saved)
	}

	publicReq := httptest.NewRequest(http.MethodGet, "/api/v1/settings/app-name", nil)
	publicRec := httptest.NewRecorder()
	handler.ServeHTTP(publicRec, publicReq)
	if publicRec.Code != http.StatusOK {
		t.Fatalf("expected 200 from public endpoint, got %d", publicRec.Code)
	}
	var publicPayload struct {
		Data struct {
			AppName string `json:"appName"`
		} `json:"data"`
	}
	if err := json.Unmarshal(publicRec.Body.Bytes(), &publicPayload); err != nil {
		t.Fatalf("decode public response: %v", err)
	}
	if publicPayload.Data.AppName != "NMS Warga" {
		t.Fatalf("expected public app name NMS Warga, got %q", publicPayload.Data.AppName)
	}
}

func TestUpdateBrandingSettingsKeepsUnchangedField(t *testing.T) {
	store := &stubAppSettingsStore{settings: appsettings.Settings{
		AppName:   "NMS Warga",
		BrandName: "Berkah WiFi",
	}}
	handler := newBrandingHandler(store)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/settings/branding", strings.NewReader(`{"appName":"Jaringanku Baru"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if store.saved == nil || store.saved.AppName != "Jaringanku Baru" || store.saved.BrandName != "Berkah WiFi" {
		t.Fatalf("expected brand to be preserved, got %+v", store.saved)
	}
}

func TestUpdateBrandingSettingsValidation(t *testing.T) {
	cases := []string{
		`{"brandName":"X"}`,
		`{"appName":"X"}`,
		`{"appName":"A\nB"}`,
	}
	for _, body := range cases {
		store := &stubAppSettingsStore{}
		handler := newBrandingHandler(store)

		req := httptest.NewRequest(http.MethodPut, "/api/v1/settings/branding", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("body %s: expected 422, got %d: %s", body, rec.Code, rec.Body.String())
		}
		if store.saved != nil {
			t.Fatalf("body %s: invalid settings must not be saved", body)
		}
	}
}
