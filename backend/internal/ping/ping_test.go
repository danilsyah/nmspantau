package ping

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"nmsjaringanku/backend/internal/device"
)

func TestParsePingRows(t *testing.T) {
	rows := []map[string]string{
		{"received": "true", "time": "10ms"},
		{"received": "false"},
		{"received": "true", "time": "20ms"},
	}

	got := parsePingRows(rows, 3)
	if got.Received != 2 {
		t.Fatalf("expected 2 received replies, got %d", got.Received)
	}
	if got.AvgLatencyMS == nil || *got.AvgLatencyMS != 15 {
		t.Fatalf("expected avg 15ms, got %v", got.AvgLatencyMS)
	}
	if got.MaxLatencyMS == nil || *got.MaxLatencyMS != 20 {
		t.Fatalf("expected max 20ms, got %v", got.MaxLatencyMS)
	}
	if loss := got.PacketLoss(); loss != 33.33 {
		t.Fatalf("expected 33.33%% loss, got %.2f", loss)
	}
}

func TestParsePingRowsRESTCumulativeReceived(t *testing.T) {
	rows := []map[string]string{
		{"host": "8.8.8.8", "received": "0", "status": "timeout", "packet-loss": "100"},
		{"host": "8.8.8.8", "received": "1", "time": "6ms912us"},
		{"host": "8.8.8.8", "received": "2", "time": "7ms100us"},
	}

	got := parsePingRows(rows, 3)
	if got.Received != 2 {
		t.Fatalf("expected 2 answered probes, got %d", got.Received)
	}
	if got.AvgLatencyMS == nil || *got.AvgLatencyMS != 7.01 {
		t.Fatalf("expected avg 7.01ms, got %v", got.AvgLatencyMS)
	}
	if got.PacketLoss() != 33.33 {
		t.Fatalf("expected 33.33%% loss, got %.2f", got.PacketLoss())
	}
}

func TestParseTimeMS(t *testing.T) {
	cases := map[string]float64{
		"1.5ms":    1.5,
		"2s":       2000,
		"500us":    0.5,
		"6ms912us": 6.912,
		"1s500ms":  1500,
		"12":       12,
	}
	for raw, expected := range cases {
		got := parseTimeMS(raw)
		if got == nil || *got != expected {
			t.Fatalf("parseTimeMS(%q): expected %v, got %v", raw, expected, got)
		}
	}
	for _, raw := range []string{"", "n/a", "-1ms"} {
		if got := parseTimeMS(raw); got != nil {
			t.Fatalf("parseTimeMS(%q): expected nil, got %v", raw, *got)
		}
	}
}

func TestPacketLossGuards(t *testing.T) {
	if got := (ProbeResult{}).PacketLoss(); got != 100 {
		t.Fatalf("expected 100%% for empty probe, got %.2f", got)
	}
	loss := ProbeResult{Sent: 4, Received: 5}.PacketLoss()
	if loss != 0 {
		t.Fatalf("expected clamped 0%%, got %.2f", loss)
	}
}

func TestBuildHealthStatuses(t *testing.T) {
	targets := []Target{
		{Key: "ok", Name: "OK", Host: "ok.example"},
		{Key: "degraded", Name: "Degraded", Host: "degraded.example"},
		{Key: "down", Name: "Down", Host: "down.example"},
		{Key: "missing", Name: "Missing", Host: "missing.example"},
	}
	latency := 300.0
	checks := []Check{
		{TargetKey: "ok", Reachable: true, PacketLoss: 0, AvgLatencyMS: floatPtr(12)},
		{TargetKey: "degraded", Reachable: true, PacketLoss: 10, AvgLatencyMS: &latency},
		{TargetKey: "down", Reachable: false, PacketLoss: 100},
	}

	health := BuildHealth(targets, checks)
	if len(health) != len(targets) {
		t.Fatalf("expected %d health entries, got %d", len(targets), len(health))
	}
	expected := []string{StatusOK, StatusDegraded, StatusDown, StatusUnknown}
	for i, want := range expected {
		if health[i].Status != want {
			t.Fatalf("target %s: expected %s, got %s", targets[i].Key, want, health[i].Status)
		}
	}
	if health[0].DevicesChecked != 1 || health[0].DevicesReachable != 1 {
		t.Fatalf("unexpected ok counters: %+v", health[0])
	}
	if health[3].PacketLoss != 100 || health[3].CheckedAt != nil {
		t.Fatalf("unexpected missing health: %+v", health[3])
	}
}

func TestBuildDeviceHealthKeepsDevicesSeparate(t *testing.T) {
	targets := []Target{{Key: "dns", Name: "DNS", Host: "8.8.8.8"}}
	goodLatency := 12.0
	badLatency := 320.0
	checks := []Check{
		{DeviceID: 2, DeviceName: "Router B", TargetKey: "dns", Reachable: true, PacketLoss: 0, AvgLatencyMS: &badLatency},
		{DeviceID: 1, DeviceName: "Router A", TargetKey: "dns", Reachable: true, PacketLoss: 0, AvgLatencyMS: &goodLatency},
	}

	health := BuildDeviceHealth(targets, checks)
	if len(health) != 2 {
		t.Fatalf("expected 2 device entries, got %d", len(health))
	}
	if health[0].DeviceID != 2 || health[0].DeviceName != "Router B" || health[0].Status != StatusDegraded {
		t.Fatalf("unexpected first device: %+v", health[0])
	}
	if health[1].DeviceID != 1 || health[1].DeviceName != "Router A" || health[1].Status != StatusOK {
		t.Fatalf("unexpected second device: %+v", health[1])
	}
	if health[0].DevicesChecked != 1 {
		t.Fatalf("expected one check per device, got %d", health[0].DevicesChecked)
	}
}

type fakeDeviceStore struct {
	devices []device.Device
}

func (f *fakeDeviceStore) List(context.Context, device.Filter) ([]device.Device, error) {
	return f.devices, nil
}
func (f *fakeDeviceStore) Get(context.Context, int64) (device.Device, error) {
	return device.Device{}, device.ErrNotFound
}
func (f *fakeDeviceStore) Create(context.Context, device.Input) (device.Device, error) {
	return device.Device{}, nil
}
func (f *fakeDeviceStore) Update(context.Context, int64, device.Input) (device.Device, error) {
	return device.Device{}, nil
}
func (f *fakeDeviceStore) Delete(context.Context, int64) error { return nil }
func (f *fakeDeviceStore) MarkSeen(context.Context, int64, time.Time) error {
	return nil
}
func (f *fakeDeviceStore) MarkOffline(context.Context, int64) error { return nil }

type fakeStore struct {
	mu      sync.Mutex
	records []RecordInput
	pruned  []time.Time
}

func (f *fakeStore) Record(_ context.Context, input RecordInput) (Check, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.records = append(f.records, input)
	return Check{}, nil
}
func (f *fakeStore) LatestAll(context.Context) ([]Check, error) { return nil, nil }
func (f *fakeStore) History(context.Context, int64, HistoryFilter) ([]Check, error) {
	return nil, nil
}
func (f *fakeStore) PruneBefore(_ context.Context, cutoff time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pruned = append(f.pruned, cutoff)
	return 0, nil
}

type fakeProber struct{}

func (f *fakeProber) Probe(_ context.Context, _ device.Device, _ Target, count int) ProbeResult {
	return ProbeResult{Sent: count, Received: count, AvgLatencyMS: floatPtr(8)}
}

func TestWorkerSkipsNonRouterAndNonMikrotikDevices(t *testing.T) {
	devices := &fakeDeviceStore{devices: []device.Device{
		{ID: 1, DeviceType: device.TypeRouter, ConnectionType: device.ConnectionAPI, MikrotikUsername: "monitor", MikrotikPassword: "secret"},
		{ID: 2, DeviceType: device.TypeRouter, ConnectionType: device.ConnectionSNMP},
		{ID: 3, DeviceType: device.TypeSwitch, ConnectionType: device.ConnectionAPI, MikrotikUsername: "monitor", MikrotikPassword: "secret"},
	}}
	store := &fakeStore{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	worker := NewWorker(devices, store, &fakeProber{}, logger, WorkerOptions{
		Targets:   []Target{{Key: "dns", Name: "DNS", Host: "8.8.8.8"}},
		Retention: 24 * time.Hour,
	})
	worker.RunOnce(context.Background())

	if len(store.records) != 1 {
		t.Fatalf("expected 1 ping check for the MikroTik router, got %d", len(store.records))
	}
	if store.records[0].DeviceID != 1 || store.records[0].Received != DefaultCount {
		t.Fatalf("unexpected record: %+v", store.records[0])
	}
	if len(store.pruned) != 1 {
		t.Fatalf("expected prune to run once, got %d", len(store.pruned))
	}
}

func floatPtr(v float64) *float64 {
	return &v
}
