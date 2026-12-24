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
	"nmsjaringanku/backend/internal/metrics"
)

type stubInterfaceStore struct {
	listFn    func(deviceID int64) ([]metrics.InterfaceInfo, error)
	trafficFn func(deviceID int64, name string, filter metrics.HistoryFilter) ([]metrics.TrafficPoint, error)
}

func (s *stubInterfaceStore) RecordBatch(context.Context, []metrics.InterfaceRecordInput) error {
	return nil
}
func (s *stubInterfaceStore) List(_ context.Context, deviceID int64) ([]metrics.InterfaceInfo, error) {
	if s.listFn != nil {
		return s.listFn(deviceID)
	}
	return []metrics.InterfaceInfo{}, nil
}
func (s *stubInterfaceStore) Traffic(_ context.Context, deviceID int64, name string, filter metrics.HistoryFilter) ([]metrics.TrafficPoint, error) {
	if s.trafficFn != nil {
		return s.trafficFn(deviceID, name, filter)
	}
	return []metrics.TrafficPoint{}, nil
}
func (s *stubInterfaceStore) LatestStatuses(context.Context) ([]metrics.InterfaceState, error) {
	return []metrics.InterfaceState{}, nil
}
func (s *stubInterfaceStore) PruneBefore(context.Context, time.Time) (int64, error) {
	return 0, nil
}

func newInterfaceTestHandler(devices device.Store, interfaces metrics.InterfaceStore, metricStore metrics.Store) http.Handler {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(devices, metricStore, interfaces, nil, nil, logger, &stubChecker{}, &stubMikrotikChecker{}).Router()
}

func TestListInterfaces(t *testing.T) {
	store := &stubInterfaceStore{
		listFn: func(deviceID int64) ([]metrics.InterfaceInfo, error) {
			if deviceID != 0 {
				t.Fatalf("expected all devices, got %d", deviceID)
			}
			return []metrics.InterfaceInfo{{DeviceID: 7, DeviceName: "RB-01", Name: "ether1"}}, nil
		},
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/interfaces", nil)
	recorder := httptest.NewRecorder()
	newInterfaceTestHandler(&stubStore{}, store, &stubMetricStore{}).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Data []metrics.InterfaceInfo `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(payload.Data) != 1 || payload.Data[0].Name != "ether1" {
		t.Fatalf("unexpected payload: %+v", payload.Data)
	}
}

func TestListDeviceTrafficUsesInterfaceAndRange(t *testing.T) {
	var (
		gotDeviceID int64
		gotName     string
		gotFilter   metrics.HistoryFilter
	)
	devices := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			return device.Device{ID: id}, nil
		},
	}
	store := &stubInterfaceStore{
		trafficFn: func(deviceID int64, name string, filter metrics.HistoryFilter) ([]metrics.TrafficPoint, error) {
			gotDeviceID, gotName, gotFilter = deviceID, name, filter
			return []metrics.TrafficPoint{{RxBps: 100, TxBps: 50}}, nil
		},
	}

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/devices/7/traffic?interface=ether1&range=6h&limit=30",
		nil,
	)
	recorder := httptest.NewRecorder()
	newInterfaceTestHandler(devices, store, &stubMetricStore{}).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if gotDeviceID != 7 || gotName != "ether1" || gotFilter.Limit != 30 || gotFilter.From == nil {
		t.Fatalf("unexpected query: device=%d name=%q filter=%+v", gotDeviceID, gotName, gotFilter)
	}
	if diff := time.Since(*gotFilter.From); diff < 5*time.Hour || diff > 7*time.Hour {
		t.Fatalf("expected ~6h lookback, got %v", diff)
	}
}

func TestListDeviceTrafficWithoutInterfaceUsesAggregate(t *testing.T) {
	rx := uint64(1000)
	devices := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			return device.Device{ID: id}, nil
		},
	}
	metricStore := &stubMetricStore{
		historyFn: func(deviceID int64, _ metrics.HistoryFilter) ([]metrics.Metric, error) {
			return []metrics.Metric{{DeviceID: deviceID, RecordedAt: time.Now().UTC(), RxBps: &rx}}, nil
		},
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/devices/6/traffic?range=1h", nil)
	recorder := httptest.NewRecorder()
	newInterfaceTestHandler(devices, &stubInterfaceStore{}, metricStore).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Data []metrics.TrafficPoint `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(payload.Data) != 1 || payload.Data[0].RxBps != 1000 {
		t.Fatalf("expected aggregate rx=1000, got %+v", payload.Data)
	}
}

func TestListDeviceTrafficRejectsLongInterface(t *testing.T) {
	devices := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			return device.Device{ID: id}, nil
		},
	}
	name := ""
	for range 130 {
		name += "x"
	}
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/devices/7/traffic?interface="+name,
		nil,
	)
	recorder := httptest.NewRecorder()
	newInterfaceTestHandler(devices, &stubInterfaceStore{}, &stubMetricStore{}).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recorder.Code)
	}
}

func TestListInterfacesReportableFilter(t *testing.T) {
	store := &stubInterfaceStore{
		listFn: func(int64) ([]metrics.InterfaceInfo, error) {
			return []metrics.InterfaceInfo{
				{DeviceID: 1, Name: "ether1-isp"},
				{DeviceID: 1, Name: "vlan2345-PMY"},
				{DeviceID: 1, Name: "bridge-lan"},
				{DeviceID: 1, Name: "<pppoe-196sujadi>"},
				{DeviceID: 1, Name: "pppoe-out1"},
				{DeviceID: 1, Name: "lo"},
			}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/interfaces?reportable=1", nil)
	rec := httptest.NewRecorder()
	newInterfaceTestHandler(&stubStore{}, store, &stubMetricStore{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Data []metrics.InterfaceInfo `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(payload.Data) != 3 {
		t.Fatalf("expected 3 reportable interfaces, got %d: %+v", len(payload.Data), payload.Data)
	}
	for _, item := range payload.Data {
		if item.Name == "<pppoe-196sujadi>" || item.Name == "pppoe-out1" || item.Name == "lo" {
			t.Fatalf("unexpected non-reportable interface returned: %q", item.Name)
		}
	}
}
