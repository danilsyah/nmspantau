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

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/device"
	"nmsjaringanku/backend/internal/oltonu"
)

type stubONUStore struct {
	listByDeviceFn func(deviceID int64, filter oltonu.Filter) ([]oltonu.ONU, oltonu.Summary, error)
	listAllFn      func(filter oltonu.Filter) ([]oltonu.ONUWithDevice, oltonu.Summary, error)
	updateAliasFn  func(deviceID, onuID int64, alias string) (oltonu.ONU, error)
	syncFn         func(deviceID int64, polled []oltonu.PolledONU) error
}

func (s *stubONUStore) ListByDevice(_ context.Context, deviceID int64, filter oltonu.Filter) ([]oltonu.ONU, oltonu.Summary, error) {
	if s.listByDeviceFn != nil {
		return s.listByDeviceFn(deviceID, filter)
	}
	return []oltonu.ONU{}, oltonu.Summary{}, nil
}

func (s *stubONUStore) ListAll(_ context.Context, filter oltonu.Filter) ([]oltonu.ONUWithDevice, oltonu.Summary, error) {
	if s.listAllFn != nil {
		return s.listAllFn(filter)
	}
	return []oltonu.ONUWithDevice{}, oltonu.Summary{}, nil
}

func (s *stubONUStore) Get(context.Context, int64, int64) (oltonu.ONU, error) {
	return oltonu.ONU{}, oltonu.ErrNotFound
}

func (s *stubONUStore) UpdateAlias(_ context.Context, deviceID, onuID int64, alias string) (oltonu.ONU, error) {
	if s.updateAliasFn != nil {
		return s.updateAliasFn(deviceID, onuID, alias)
	}
	return oltonu.ONU{}, oltonu.ErrNotFound
}

func (s *stubONUStore) SyncDeviceONUs(_ context.Context, deviceID int64, polled []oltonu.PolledONU, _ time.Time) error {
	if s.syncFn != nil {
		return s.syncFn(deviceID, polled)
	}
	return nil
}

type stubONUPoller struct {
	pollFn func(dev device.Device) ([]oltonu.PolledONU, error)
}

func (p *stubONUPoller) PollONUs(_ context.Context, dev device.Device) ([]oltonu.PolledONU, error) {
	if p.pollFn != nil {
		return p.pollFn(dev)
	}
	return nil, nil
}

func newONUHandler(devStore device.Store, onuStore oltonu.Store, poller oltonu.Poller) http.Handler {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(devStore, nil, nil, nil, nil, logger, &stubChecker{}, &stubMikrotikChecker{}).
		WithOLTONUs(onuStore, poller).
		Router()
}

func TestListDeviceONUsRejectsNonOLT(t *testing.T) {
	devStore := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			return device.Device{ID: id, DeviceType: device.TypeRouter}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/devices/5/onus", nil)
	rec := httptest.NewRecorder()
	newONUHandler(devStore, &stubONUStore{}, &stubONUPoller{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-OLT device, got %d", rec.Code)
	}
}

func TestSyncAndListDeviceONUs(t *testing.T) {
	devStore := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			return device.Device{ID: id, DeviceType: device.TypeOLT, ConnectionType: device.ConnectionSNMP}, nil
		},
	}
	syncedCount := 0
	rx := -18.2
	onuStore := &stubONUStore{
		syncFn: func(deviceID int64, polled []oltonu.PolledONU) error {
			syncedCount = len(polled)
			return nil
		},
		listByDeviceFn: func(deviceID int64, filter oltonu.Filter) ([]oltonu.ONU, oltonu.Summary, error) {
			return []oltonu.ONU{
				{ID: 10, DeviceID: deviceID, PONPort: "0/1/1", ONUNumber: 3, MACAddress: "78:1d:4a:82:fa:ec", Status: oltonu.StatusOnline, RxPowerDBm: &rx},
			}, oltonu.Summary{Total: 1, Online: 1}, nil
		},
	}
	poller := &stubONUPoller{
		pollFn: func(dev device.Device) ([]oltonu.PolledONU, error) {
			return []oltonu.PolledONU{{ONUKey: "21495811", Status: oltonu.StatusOnline}}, nil
		},
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/devices/16/onus/sync", nil)
	rec := httptest.NewRecorder()
	newONUHandler(devStore, onuStore, poller).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if syncedCount != 1 {
		t.Fatalf("expected 1 polled ONU synced, got %d", syncedCount)
	}

	var payload struct {
		Data    []oltonu.ONU   `json:"data"`
		Summary oltonu.Summary `json:"summary"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(payload.Data) != 1 || payload.Summary.Online != 1 {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}

func TestUpdateONUAlias(t *testing.T) {
	onuStore := &stubONUStore{
		updateAliasFn: func(deviceID, onuID int64, alias string) (oltonu.ONU, error) {
			return oltonu.ONU{ID: onuID, DeviceID: deviceID, Alias: alias, DisplayName: alias}, nil
		},
	}

	body := `{"alias":"  Rumah Pak Budi - ODP 03  "}`
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/devices/16/onus/10", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	newONUHandler(&stubStore{}, onuStore, &stubONUPoller{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var payload struct {
		Data oltonu.ONU `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Data.Alias != "Rumah Pak Budi - ODP 03" {
		t.Fatalf("expected trimmed alias, got %q", payload.Data.Alias)
	}
}
