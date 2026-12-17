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

	"nmsjaringanku/backend/internal/device"
	"nmsjaringanku/backend/internal/ping"
)

type stubPingStore struct {
	latestAllFn func() ([]ping.Check, error)
	historyFn   func(deviceID int64, filter ping.HistoryFilter) ([]ping.Check, error)
}

func (s *stubPingStore) Record(context.Context, ping.RecordInput) (ping.Check, error) {
	return ping.Check{}, nil
}
func (s *stubPingStore) LatestAll(context.Context) ([]ping.Check, error) {
	if s.latestAllFn != nil {
		return s.latestAllFn()
	}
	return []ping.Check{}, nil
}
func (s *stubPingStore) History(_ context.Context, deviceID int64, filter ping.HistoryFilter) ([]ping.Check, error) {
	if s.historyFn != nil {
		return s.historyFn(deviceID, filter)
	}
	return []ping.Check{}, nil
}
func (s *stubPingStore) PruneBefore(context.Context, time.Time) (int64, error) {
	return 0, nil
}

func newPingTestHandler(devices device.Store, pingStore ping.Store) http.Handler {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(devices, &stubMetricStore{}, nil, pingStore, nil, logger, &stubChecker{}, &stubMikrotikChecker{}).Router()
}

func TestListPingHealthAggregatesChecks(t *testing.T) {
	latency := 20.0
	store := &stubPingStore{
		latestAllFn: func() ([]ping.Check, error) {
			return []ping.Check{
				{TargetKey: "dns_google", Reachable: true, PacketLoss: 0, AvgLatencyMS: &latency},
				{TargetKey: "youtube", Reachable: false, PacketLoss: 100},
			}, nil
		},
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/ping/health", nil)
	recorder := httptest.NewRecorder()
	newPingTestHandler(&stubStore{}, store).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Data []ping.TargetHealth `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(payload.Data) != len(ping.DefaultTargets()) {
		t.Fatalf("expected %d targets, got %d", len(ping.DefaultTargets()), len(payload.Data))
	}
	if payload.Data[0].Status != ping.StatusOK {
		t.Fatalf("expected dns_google ok, got %s", payload.Data[0].Status)
	}
	if payload.Data[2].Status != ping.StatusDown {
		t.Fatalf("expected youtube down, got %s", payload.Data[2].Status)
	}
}

func TestListDevicePingHealthSeparatesRouters(t *testing.T) {
	latency := 30.0
	store := &stubPingStore{
		latestAllFn: func() ([]ping.Check, error) {
			return []ping.Check{
				{DeviceID: 1, DeviceName: "Router A", TargetKey: "dns_google", Reachable: true, PacketLoss: 0, AvgLatencyMS: &latency},
				{DeviceID: 2, DeviceName: "Router B", TargetKey: "dns_google", Reachable: false, PacketLoss: 100},
			}, nil
		},
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/ping/health/devices", nil)
	recorder := httptest.NewRecorder()
	newPingTestHandler(&stubStore{}, store).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Data []ping.DeviceTargetHealth `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(payload.Data) != 2*len(ping.DefaultTargets()) {
		t.Fatalf("expected health per device and target, got %d", len(payload.Data))
	}
	if payload.Data[0].DeviceID != 1 || payload.Data[0].Status != ping.StatusOK {
		t.Fatalf("unexpected first device entry: %+v", payload.Data[0])
	}
	if payload.Data[len(ping.DefaultTargets())].DeviceID != 2 ||
		payload.Data[len(ping.DefaultTargets())].Status != ping.StatusDown {
		t.Fatalf("unexpected second device entry: %+v", payload.Data[len(ping.DefaultTargets())])
	}
}

func TestListDevicePingChecksParsesFilter(t *testing.T) {
	var received ping.HistoryFilter
	devices := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			return device.Device{ID: id}, nil
		},
	}
	store := &stubPingStore{
		historyFn: func(_ int64, filter ping.HistoryFilter) ([]ping.Check, error) {
			received = filter
			return []ping.Check{{ID: 9, DeviceID: 2}}, nil
		},
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/devices/2/ping?range=6h&limit=10", nil)
	recorder := httptest.NewRecorder()
	newPingTestHandler(devices, store).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if received.Limit != 10 || received.From == nil {
		t.Fatalf("unexpected filter: %+v", received)
	}
}

func TestListDevicePingChecksRejectsInvalidQuery(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/devices/2/ping?limit=5000", nil)
	recorder := httptest.NewRecorder()
	newPingTestHandler(&stubStore{}, &stubPingStore{}).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recorder.Code)
	}
}
