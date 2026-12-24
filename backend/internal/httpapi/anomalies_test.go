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

	"nmsjaringanku/backend/internal/anomaly"
)

func newAnomalyHandler(store anomaly.Store) http.Handler {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(&stubStore{}, nil, nil, nil, nil, logger, &stubChecker{}, &stubMikrotikChecker{}).
		WithAnomalies(store).
		Router()
}

type stubAnomalyStore struct {
	lastFilter anomaly.Filter
	report     anomaly.Report
}

func (s *stubAnomalyStore) Report(_ context.Context, filter anomaly.Filter) (anomaly.Report, error) {
	s.lastFilter = filter
	return s.report, nil
}

func TestListAnomaliesPassesFilters(t *testing.T) {
	store := &stubAnomalyStore{
		report: anomaly.Report{
			Window:      anomaly.Window6h,
			GeneratedAt: time.Date(2026, 12, 17, 6, 0, 0, 0, time.UTC),
			Summary:     anomaly.Summary{Total: 1, Flapping: 1, PPPoE: 1, TotalTransitions: 7},
			Items: []anomaly.Item{
				{
					Category:    anomaly.CategoryPPPoE,
					Severity:    anomaly.SeverityFlapping,
					DeviceID:    6,
					DeviceName:  "RO-X86",
					SubjectKey:  "<pppoe-196sujadi>",
					SubjectName: "<pppoe-196sujadi>",
					Transitions: 7,
				},
			},
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/anomalies?window=6h&category=pppoe&severity=flapping&deviceId=6&minTransitions=4", nil)
	rec := httptest.NewRecorder()
	newAnomalyHandler(store).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if store.lastFilter.Window != anomaly.Window6h ||
		store.lastFilter.Category != anomaly.CategoryPPPoE ||
		store.lastFilter.Severity != anomaly.SeverityFlapping ||
		store.lastFilter.DeviceID != 6 ||
		store.lastFilter.MinTransitions != 4 {
		t.Fatalf("unexpected filter passed to store: %+v", store.lastFilter)
	}

	var payload struct {
		Data anomaly.Report `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Data.Summary.Total != 1 || len(payload.Data.Items) != 1 {
		t.Fatalf("unexpected payload: %+v", payload.Data)
	}
}

func TestListAnomaliesRejectsInvalidFilters(t *testing.T) {
	handler := newAnomalyHandler(&stubAnomalyStore{})
	for _, path := range []string{
		"/api/v1/anomalies?window=30d",
		"/api/v1/anomalies?category=wifi",
		"/api/v1/anomalies?severity=high",
		"/api/v1/anomalies?severity=unstable",
		"/api/v1/anomalies?deviceId=abc",
		"/api/v1/anomalies?minTransitions=1",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d: %s", path, rec.Code, rec.Body.String())
		}
	}
}
