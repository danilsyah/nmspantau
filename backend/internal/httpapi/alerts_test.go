package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/alert"
)

type stubAlertStore struct {
	listFn func(filter alert.Filter) ([]alert.Event, error)
	got    alert.Filter
}

func (s *stubAlertStore) Record(context.Context, alert.Event) (int64, error) { return 0, nil }

func (s *stubAlertStore) MarkDelivery(context.Context, int64, bool, string, time.Time) error {
	return nil
}

func (s *stubAlertStore) MarkTelegramDelivery(context.Context, int64, bool, string, time.Time) error {
	return nil
}

func (s *stubAlertStore) List(_ context.Context, filter alert.Filter) ([]alert.Event, error) {
	s.got = filter
	if s.listFn != nil {
		return s.listFn(filter)
	}
	return []alert.Event{}, nil
}

func newAlertHandler(store alert.Store) http.Handler {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(&stubStore{}, nil, nil, nil, nil, logger, &stubChecker{}, &stubMikrotikChecker{}).
		WithAlerts(store).
		Router()
}

func TestListAlertsAppliesFilters(t *testing.T) {
	store := &stubAlertStore{
		listFn: func(filter alert.Filter) ([]alert.Event, error) {
			return []alert.Event{{ID: 9, DeviceID: filter.DeviceID, Source: filter.Source, Status: filter.Status}}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/alerts?limit=25&deviceId=7&source=interface&status=offline", nil)
	rec := httptest.NewRecorder()
	newAlertHandler(store).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if store.got.Limit != 25 || store.got.DeviceID != 7 || store.got.Source != alert.SourceInterface || store.got.Status != alert.StatusOffline {
		t.Fatalf("unexpected filter: %+v", store.got)
	}

	var payload struct {
		Data []alert.Event `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(payload.Data) != 1 || payload.Data[0].ID != 9 {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}

func TestListAlertsRejectsInvalidFilters(t *testing.T) {
	cases := []string{
		"/api/v1/alerts?limit=0",
		"/api/v1/alerts?deviceId=abc",
		"/api/v1/alerts?source=invalid",
		"/api/v1/alerts?status=unknown",
	}
	for _, path := range cases {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		newAlertHandler(&stubAlertStore{}).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d", path, rec.Code)
		}
	}

	// source=device is now a valid filter for device down/recovery alerts.
	reqDev := httptest.NewRequest(http.MethodGet, "/api/v1/alerts?source=device", nil)
	recDev := httptest.NewRecorder()
	newAlertHandler(&stubAlertStore{}).ServeHTTP(recDev, reqDev)
	if recDev.Code != http.StatusOK {
		t.Fatalf("/api/v1/alerts?source=device: expected 200, got %d", recDev.Code)
	}
}

func TestListAlertsWithoutStoreReturnsEmpty(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := New(&stubStore{}, nil, nil, nil, nil, logger, &stubChecker{}, &stubMikrotikChecker{}).Router()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/alerts", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Body.String() != `{"data":[]}` {
		t.Fatalf("unexpected body: %s", rec.Body.String())
	}
}
