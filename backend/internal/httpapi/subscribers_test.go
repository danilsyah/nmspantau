package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"nmsjaringanku/backend/internal/appsettings"
	"nmsjaringanku/backend/internal/subscribers"
)

type fakeSubscribersStore struct {
	snapshot subscribers.Snapshot
	summary  subscribers.Summary
	lastFlt  subscribers.Filter
}

func (f *fakeSubscribersStore) SyncDevice(context.Context, int64, time.Time, []subscribers.SessionInput) error {
	return nil
}
func (f *fakeSubscribersStore) PruneStaleSessions(context.Context, time.Time) (int64, error) {
	return 0, nil
}
func (f *fakeSubscribersStore) PruneCountsBefore(context.Context, time.Time) (int64, error) {
	return 0, nil
}
func (f *fakeSubscribersStore) Snapshot(_ context.Context, filter subscribers.Filter) (subscribers.Snapshot, error) {
	f.lastFlt = filter
	return f.snapshot, nil
}
func (f *fakeSubscribersStore) Summary(context.Context) (subscribers.Summary, error) {
	return f.summary, nil
}
func (f *fakeSubscribersStore) EvaluateDropCandidates(context.Context, time.Duration, time.Duration) ([]subscribers.DropCandidate, error) {
	return nil, nil
}

type fakeAppSettingsWithSubAlert struct {
	branding appsettings.Settings
	subAlert appsettings.SubscriberAlertSettings
}

func (f *fakeAppSettingsWithSubAlert) Get(context.Context) (appsettings.Settings, error) {
	return f.branding, nil
}
func (f *fakeAppSettingsWithSubAlert) Save(_ context.Context, s appsettings.Settings) error {
	f.branding = s
	return nil
}
func (f *fakeAppSettingsWithSubAlert) GetSubscriberAlert(context.Context) (appsettings.SubscriberAlertSettings, error) {
	return f.subAlert, nil
}
func (f *fakeAppSettingsWithSubAlert) SaveSubscriberAlert(_ context.Context, s appsettings.SubscriberAlertSettings) error {
	now := time.Now().UTC()
	s.UpdatedAt = &now
	f.subAlert = s
	return nil
}

func TestListSubscribersAndValidation(t *testing.T) {
	store := &fakeSubscribersStore{
		snapshot: subscribers.Snapshot{
			Summary: subscribers.Summary{Total: 12, PPPoE: 10, Hotspot: 2, RouterCount: 1},
			Range:   subscribers.Range6h,
		},
		summary: subscribers.Summary{Total: 12, PPPoE: 10, Hotspot: 2, RouterCount: 1},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := New(nil, nil, nil, nil, nil, logger, nil, nil).WithSubscribers(store).Router()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/subscribers?range=6h&service=pppoe&deviceId=6", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/subscribers status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if store.lastFlt.Range != subscribers.Range6h || store.lastFlt.Service != subscribers.ServicePPPoE || store.lastFlt.DeviceID != 6 {
		t.Fatalf("unexpected filter forwarded: %+v", store.lastFlt)
	}

	badReq := httptest.NewRequest(http.MethodGet, "/api/v1/subscribers?range=7d", nil)
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid range, got %d", badRec.Code)
	}

	sumReq := httptest.NewRequest(http.MethodGet, "/api/v1/subscribers/summary", nil)
	sumRec := httptest.NewRecorder()
	router.ServeHTTP(sumRec, sumReq)
	if sumRec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/subscribers/summary status = %d", sumRec.Code)
	}
}

func TestSubscriberAlertSettingsEndpoints(t *testing.T) {
	settingsStore := &fakeAppSettingsWithSubAlert{
		subAlert: appsettings.SubscriberAlertSettings{Enabled: true, DropPercent: 20, MinSessions: 10},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := New(nil, nil, nil, nil, nil, logger, nil, nil).WithAppSettings(settingsStore).Router()

	body := bytes.NewBufferString(`{"enabled":true,"dropPercent":35,"minSessions":25}`)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/settings/subscriber-alerts", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data subscriberAlertSettingsView `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Data.DropPercent != 35 || resp.Data.MinSessions != 25 || !resp.Data.Enabled {
		t.Fatalf("unexpected saved settings: %+v", resp.Data)
	}

	// Out-of-range dropPercent must return 422
	badBody := bytes.NewBufferString(`{"enabled":true,"dropPercent":2,"minSessions":0}`)
	badReq := httptest.NewRequest(http.MethodPut, "/api/v1/settings/subscriber-alerts", badBody)
	badReq.Header.Set("Content-Type", "application/json")
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for invalid threshold, got %d", badRec.Code)
	}
}
