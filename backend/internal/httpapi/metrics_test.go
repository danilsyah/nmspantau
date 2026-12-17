package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"nmsjaringanku/backend/internal/device"
	"nmsjaringanku/backend/internal/metrics"
)

type stubMetricStore struct {
	latestAllFn      func() ([]metrics.Metric, error)
	latestByDeviceFn func(deviceID int64) (*metrics.Metric, error)
	historyFn        func(deviceID int64, filter metrics.HistoryFilter) ([]metrics.Metric, error)
	trafficFn        func(filter metrics.HistoryFilter) ([]metrics.TrafficPoint, error)
}

func (s *stubMetricStore) Record(context.Context, metrics.RecordInput) (metrics.Metric, error) {
	return metrics.Metric{}, nil
}

func (s *stubMetricStore) LatestByDevice(_ context.Context, deviceID int64) (*metrics.Metric, error) {
	if s.latestByDeviceFn != nil {
		return s.latestByDeviceFn(deviceID)
	}
	return nil, nil
}

func (s *stubMetricStore) LatestAll(context.Context) ([]metrics.Metric, error) {
	if s.latestAllFn != nil {
		return s.latestAllFn()
	}
	return []metrics.Metric{}, nil
}

func (s *stubMetricStore) History(_ context.Context, deviceID int64, filter metrics.HistoryFilter) ([]metrics.Metric, error) {
	if s.historyFn != nil {
		return s.historyFn(deviceID, filter)
	}
	return []metrics.Metric{}, nil
}

func (s *stubMetricStore) Traffic(_ context.Context, filter metrics.HistoryFilter) ([]metrics.TrafficPoint, error) {
	if s.trafficFn != nil {
		return s.trafficFn(filter)
	}
	return []metrics.TrafficPoint{}, nil
}

func (s *stubMetricStore) PruneBefore(context.Context, time.Time) (int64, error) {
	return 0, nil
}

func TestListLatestMetrics(t *testing.T) {
	cpu := 18.5
	metricStore := &stubMetricStore{
		latestAllFn: func() ([]metrics.Metric, error) {
			return []metrics.Metric{
				{ID: 1, DeviceID: 5, Reachable: true, CPUUsage: &cpu},
			}, nil
		},
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/metrics/latest", nil)
	recorder := httptest.NewRecorder()
	newTestHandlerFull(&stubStore{}, metricStore, &stubChecker{}, &stubMikrotikChecker{}).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var payload struct {
		Data []metrics.Metric `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(payload.Data) != 1 || payload.Data[0].DeviceID != 5 {
		t.Fatalf("unexpected payload: %+v", payload.Data)
	}
}

func TestListTrafficUsesRangeFilter(t *testing.T) {
	var received metrics.HistoryFilter
	metricStore := &stubMetricStore{
		trafficFn: func(filter metrics.HistoryFilter) ([]metrics.TrafficPoint, error) {
			received = filter
			return []metrics.TrafficPoint{{RxBps: 1000, TxBps: 500}}, nil
		},
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/metrics/traffic?range=6h&limit=30", nil)
	recorder := httptest.NewRecorder()
	newTestHandlerFull(&stubStore{}, metricStore, &stubChecker{}, &stubMikrotikChecker{}).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if received.Limit != 30 || received.From == nil {
		t.Fatalf("unexpected filter: %+v", received)
	}
	diff := time.Since(*received.From)
	if diff < 5*time.Hour || diff > 7*time.Hour {
		t.Fatalf("expected ~6h lookback, got %v", diff)
	}
}

func TestGetLatestDeviceMetricNotFoundAndEmpty(t *testing.T) {
	devStore := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			if id == 1 {
				return device.Device{ID: 1}, nil
			}
			return device.Device{}, device.ErrNotFound
		},
	}
	metricStore := &stubMetricStore{}
	handler := newTestHandlerFull(devStore, metricStore, &stubChecker{}, &stubMikrotikChecker{})

	reqNotFound := httptest.NewRequest(http.MethodGet, "/api/v1/devices/99/metrics/latest", nil)
	recNotFound := httptest.NewRecorder()
	handler.ServeHTTP(recNotFound, reqNotFound)
	if recNotFound.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", recNotFound.Code)
	}

	reqEmpty := httptest.NewRequest(http.MethodGet, "/api/v1/devices/1/metrics/latest", nil)
	recEmpty := httptest.NewRecorder()
	handler.ServeHTTP(recEmpty, reqEmpty)
	if recEmpty.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recEmpty.Code)
	}
}

func TestListDeviceMetricsParsesRangeAndLimit(t *testing.T) {
	var receivedFilter metrics.HistoryFilter
	devStore := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			return device.Device{ID: id}, nil
		},
	}
	metricStore := &stubMetricStore{
		historyFn: func(deviceID int64, filter metrics.HistoryFilter) ([]metrics.Metric, error) {
			receivedFilter = filter
			return []metrics.Metric{{ID: 10, DeviceID: deviceID, Reachable: true}}, nil
		},
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/devices/3/metrics?range=7d&limit=50", nil)
	recorder := httptest.NewRecorder()
	newTestHandlerFull(devStore, metricStore, &stubChecker{}, &stubMikrotikChecker{}).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if receivedFilter.Limit != 50 {
		t.Fatalf("expected limit 50, got %d", receivedFilter.Limit)
	}
	if receivedFilter.From == nil {
		t.Fatal("expected From to be computed from range=7d")
	}
	diff := time.Since(*receivedFilter.From)
	if diff < 6*24*time.Hour || diff > 8*24*time.Hour {
		t.Fatalf("expected ~7d lookback, got %v", diff)
	}
}

func TestListDeviceMetricsRejectsInvalidQuery(t *testing.T) {
	handler := newTestHandlerFull(&stubStore{}, &stubMetricStore{}, &stubChecker{}, &stubMikrotikChecker{})

	for _, url := range []string{
		"/api/v1/devices/1/metrics?range=bogus",
		"/api/v1/devices/1/metrics?limit=5000",
		"/api/v1/devices/1/metrics?from=not-a-time",
		"/api/v1/devices/1/metrics?from=2026-12-02T00:00:00Z&to=2026-12-01T00:00:00Z",
	} {
		req := httptest.NewRequest(http.MethodGet, url, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d", url, rec.Code)
		}
	}
}
