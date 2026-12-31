package alert

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"nmsjaringanku/backend/internal/appsettings"
	"nmsjaringanku/backend/internal/metrics"
)

type fakeSource struct {
	devices    []DeviceState
	onus       []ONUState
	interfaces []metrics.InterfaceState
}

func (f *fakeSource) CurrentDevices(context.Context) ([]DeviceState, error) {
	return f.devices, nil
}

func (f *fakeSource) CurrentONUs(context.Context) ([]ONUState, error) {
	return f.onus, nil
}

func (f *fakeSource) CurrentInterfaces(context.Context) ([]metrics.InterfaceState, error) {
	return f.interfaces, nil
}

type delivery struct {
	id      int64
	sent    bool
	message string
}

type fakeStore struct {
	events       []Event
	deliveries   []delivery
	tgDeliveries []delivery
	nextID       int64
}

func (f *fakeStore) Record(_ context.Context, event Event) (int64, error) {
	f.nextID++
	f.events = append(f.events, event)
	return f.nextID, nil
}

func (f *fakeStore) MarkDelivery(_ context.Context, id int64, sent bool, errMessage string, _ time.Time) error {
	f.deliveries = append(f.deliveries, delivery{id: id, sent: sent, message: errMessage})
	return nil
}

func (f *fakeStore) MarkTelegramDelivery(_ context.Context, id int64, sent bool, errMessage string, _ time.Time) error {
	f.tgDeliveries = append(f.tgDeliveries, delivery{id: id, sent: sent, message: errMessage})
	return nil
}

func (f *fakeStore) List(context.Context, Filter) ([]Event, error) {
	return f.events, nil
}

type fakeNotifier struct {
	events []Event
	err    error
}

func (f *fakeNotifier) Send(_ context.Context, event Event) error {
	f.events = append(f.events, event)
	return f.err
}

func newTestWorker(source Source, store Store, notifier Notifier) *Worker {
	return NewWorker(source, store, notifier, slog.New(slog.NewTextHandler(io.Discard, nil)), WorkerOptions{})
}

func TestWorkerOnlyEmitsOnlineOfflineTransitions(t *testing.T) {
	source := &fakeSource{
		onus: []ONUState{
			{DeviceID: 1, DeviceName: "OLT-A", Key: "onu-1", Name: "Rumah Budi", Status: "online"},
		},
		interfaces: []metrics.InterfaceState{
			{DeviceID: 2, DeviceName: "RB-Core", Name: "ether1", Status: "up"},
		},
	}
	store := &fakeStore{}
	notifier := &fakeNotifier{}
	worker := newTestWorker(source, store, notifier)
	ctx := context.Background()

	// The first snapshot is cached so a restart never replays old transitions.
	worker.RunOnce(ctx)
	if len(store.events) != 0 || len(notifier.events) != 0 {
		t.Fatalf("expected no alerts on first snapshot, got store=%d notifier=%d", len(store.events), len(notifier.events))
	}

	source.onus[0].Status = "offline"
	source.interfaces[0].Status = "down"
	worker.RunOnce(ctx)

	if len(store.events) != 2 {
		t.Fatalf("expected 2 recorded alerts, got %d", len(store.events))
	}
	if len(notifier.events) != 2 {
		t.Fatalf("expected 2 notified alerts, got %d", len(notifier.events))
	}
	if len(store.deliveries) != 2 || !store.deliveries[0].sent || !store.deliveries[1].sent {
		t.Fatalf("expected both alerts marked as sent, got %+v", store.deliveries)
	}

	bySource := make(map[SourceType]Event)
	for _, event := range store.events {
		bySource[event.Source] = event
		if event.Message == "" {
			t.Fatalf("expected rendered message for %+v", event)
		}
	}
	if event := bySource[SourceONU]; event.Status != StatusOffline || event.SubjectName != "Rumah Budi" {
		t.Fatalf("unexpected ONU alert: %+v", event)
	}
	if event := bySource[SourceInterface]; event.Status != StatusOffline || event.SubjectName != "ether1" {
		t.Fatalf("unexpected interface alert: %+v", event)
	}

	// No state change, no duplicate alert.
	worker.RunOnce(ctx)
	if len(store.events) != 2 {
		t.Fatalf("expected no duplicate alerts, got %d", len(store.events))
	}

	source.onus[0].Status = "online"
	source.interfaces[0].Status = "up"
	worker.RunOnce(ctx)
	if len(store.events) != 4 {
		t.Fatalf("expected 2 recovery alerts, got %d total", len(store.events))
	}
	for _, event := range store.events[2:] {
		if event.Status != StatusOnline {
			t.Fatalf("expected online recovery alert, got %+v", event)
		}
	}
}

func TestWorkerRecordsFailedDelivery(t *testing.T) {
	source := &fakeSource{
		interfaces: []metrics.InterfaceState{
			{DeviceID: 1, DeviceName: "RB-Core", Name: "ether1", Status: "up"},
		},
	}
	store := &fakeStore{}
	notifier := &fakeNotifier{err: errors.New("gateway down")}
	worker := newTestWorker(source, store, notifier)
	ctx := context.Background()

	worker.RunOnce(ctx)
	source.interfaces[0].Status = "down"
	worker.RunOnce(ctx)

	if len(store.events) != 1 {
		t.Fatalf("expected 1 recorded alert, got %d", len(store.events))
	}
	if len(store.deliveries) != 1 {
		t.Fatalf("expected 1 delivery result, got %d", len(store.deliveries))
	}
	if store.deliveries[0].sent || store.deliveries[0].message != "gateway down" {
		t.Fatalf("unexpected delivery result: %+v", store.deliveries[0])
	}
}

func TestWorkerSkipsDeliveryWhenNotifierDisabled(t *testing.T) {
	source := &fakeSource{
		interfaces: []metrics.InterfaceState{
			{DeviceID: 1, DeviceName: "RB-Core", Name: "ether1", Status: "up"},
		},
	}
	store := &fakeStore{}
	worker := newTestWorker(source, store, NoopNotifier{})
	ctx := context.Background()

	worker.RunOnce(ctx)
	source.interfaces[0].Status = "down"
	worker.RunOnce(ctx)

	if len(store.deliveries) != 1 {
		t.Fatalf("expected 1 delivery result, got %d", len(store.deliveries))
	}
	if store.deliveries[0].sent {
		t.Fatalf("expected unsent alert when gateway is disabled")
	}
}

func TestWorkerKeepsLastKnownStatusThroughUnknown(t *testing.T) {
	source := &fakeSource{
		onus: []ONUState{
			{DeviceID: 1, DeviceName: "OLT-A", Key: "onu-1", Name: "Rumah Budi", Status: "online"},
		},
	}
	store := &fakeStore{}
	worker := newTestWorker(source, store, &fakeNotifier{})
	ctx := context.Background()

	worker.RunOnce(ctx)
	source.onus[0].Status = "unknown"
	worker.RunOnce(ctx)
	source.onus[0].Status = "offline"
	worker.RunOnce(ctx)

	if len(store.events) != 1 {
		t.Fatalf("expected one offline alert after unknown, got %+v", store.events)
	}
	if store.events[0].Status != StatusOffline {
		t.Fatalf("expected offline alert, got %+v", store.events[0])
	}
}

func TestWorkerDeliversToTelegramIndependentlyOfWhatsApp(t *testing.T) {
	source := &fakeSource{
		onus: []ONUState{
			{DeviceID: 1, DeviceName: "OLT-A", Key: "onu-1", Name: "Rumah Budi", Status: "online"},
		},
	}
	store := &fakeStore{}
	waNotifier := &fakeNotifier{err: ErrNotConfigured}
	tgNotifier := &fakeNotifier{}
	worker := NewWorker(
		source,
		store,
		waNotifier,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		WorkerOptions{TelegramNotifier: tgNotifier},
	)
	ctx := context.Background()

	worker.RunOnce(ctx)
	source.onus[0].Status = "offline"
	worker.RunOnce(ctx)

	if len(store.deliveries) != 1 || store.deliveries[0].sent {
		t.Fatalf("expected WA skipped, got %+v", store.deliveries)
	}
	if len(store.tgDeliveries) != 1 || !store.tgDeliveries[0].sent {
		t.Fatalf("expected Telegram delivered, got %+v", store.tgDeliveries)
	}
	if len(tgNotifier.events) != 1 {
		t.Fatalf("expected 1 Telegram event, got %d", len(tgNotifier.events))
	}
}

func TestWorkerIncludesBrandAndLastKnownOpticalPowerOnOffline(t *testing.T) {
	rx := -21.45
	tx := 2.10
	source := &fakeSource{
		onus: []ONUState{
			{
				DeviceID:   1,
				DeviceName: "OLT-E-CDATA-01",
				Key:        "onu-6",
				Name:       "epon 0/1/2 onu 6",
				MACAddress: "78:1d:4a:82:fa:ec",
				Status:     "online",
				RxPowerDBm: &rx,
				TxPowerDBm: &tx,
			},
		},
		interfaces: []metrics.InterfaceState{
			{
				DeviceID:   2,
				DeviceName: "RO-X86",
				Name:       "<pppoe-11wasti>",
				Status:     "up",
				CallerID:   "C4:AD:34:12:34:56",
			},
		},
	}
	store := &fakeStore{}
	tgNotifier := &fakeNotifier{}
	worker := NewWorker(
		source,
		store,
		&fakeNotifier{err: ErrNotConfigured},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		WorkerOptions{
			TelegramNotifier: tgNotifier,
			BrandReader:      &stubBrandReader{settings: appsettings.Settings{BrandName: "Nusantara WiFi"}},
		},
	)
	ctx := context.Background()

	worker.RunOnce(ctx)
	source.onus[0].Status = "offline"
	source.onus[0].RxPowerDBm = nil
	source.onus[0].TxPowerDBm = nil
	source.interfaces[0].Status = "down"
	source.interfaces[0].CallerID = ""
	worker.RunOnce(ctx)

	if len(tgNotifier.events) != 2 {
		t.Fatalf("expected 2 Telegram events, got %d", len(tgNotifier.events))
	}
	bySource := make(map[SourceType]string)
	for _, ev := range tgNotifier.events {
		bySource[ev.Source] = ev.Message
	}
	for _, want := range []string{
		"[Nusantara WiFi] ONU Offline",
		"MAC Address: 78:1D:4A:82:FA:EC",
		"Redaman terakhir: Rx -21.45 dBm | Tx 2.10 dBm",
	} {
		if !strings.Contains(bySource[SourceONU], want) {
			t.Fatalf("expected %q in ONU message %q", want, bySource[SourceONU])
		}
	}
	for _, want := range []string{
		"[Nusantara WiFi] Interface Offline",
		"Subjek: <pppoe-11wasti>",
		"Caller ID: C4:AD:34:12:34:56",
	} {
		if !strings.Contains(bySource[SourceInterface], want) {
			t.Fatalf("expected %q in interface message %q", want, bySource[SourceInterface])
		}
	}
}

func TestWorkerDeviceDownAndRecoveryWithDowntimeDuration(t *testing.T) {
	downAt := time.Date(2026, 12, 31, 1, 15, 0, 0, time.UTC) // 08.15 WIB
	downtimeSec := uint64(870)                               // 14m 30d

	source := &fakeSource{
		devices: []DeviceState{
			{
				DeviceID:   16,
				DeviceName: "OLT-E-CDATA-01",
				DeviceType: "olt",
				IPAddress:  "103.115.20.20",
				Status:     "online",
			},
		},
	}
	store := &fakeStore{}
	waNotifier := &fakeNotifier{}
	tgNotifier := &fakeNotifier{}
	worker := NewWorker(
		source,
		store,
		waNotifier,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		WorkerOptions{
			TelegramNotifier: tgNotifier,
			BrandReader:      &stubBrandReader{settings: appsettings.Settings{BrandName: "AsyaRaya.Net"}},
		},
	)
	ctx := context.Background()

	// Initial snapshot caches state without notifying.
	worker.RunOnce(ctx)
	if len(waNotifier.events) != 0 {
		t.Fatalf("expected 0 alerts on init, got %d", len(waNotifier.events))
	}

	// Device goes DOWN.
	source.devices[0].Status = "offline"
	source.devices[0].StatusChangedAt = &downAt
	source.devices[0].LastOfflineAt = &downAt
	worker.RunOnce(ctx)

	if len(waNotifier.events) != 1 || len(tgNotifier.events) != 1 {
		t.Fatalf("expected 1 down alert on WA & TG, got wa=%d tg=%d", len(waNotifier.events), len(tgNotifier.events))
	}
	downMsg := waNotifier.events[0].Message
	for _, want := range []string{
		"[AsyaRaya.Net] Perangkat Down",
		"Perangkat: OLT-E-CDATA-01",
		"Jenis: OLT",
		"IP Address: 103.115.20.20",
		"Waktu Down: 31 Des 2026 08.15 WIB",
	} {
		if !strings.Contains(downMsg, want) {
			t.Fatalf("expected %q in device down message:\n%s", want, downMsg)
		}
	}

	// Device recovers ONLINE after 14m 30d.
	source.devices[0].Status = "online"
	source.devices[0].LastOfflineAt = &downAt
	source.devices[0].LastDowntimeSec = &downtimeSec
	worker.RunOnce(ctx)

	if len(waNotifier.events) != 2 || len(tgNotifier.events) != 2 {
		t.Fatalf("expected recovery alert on WA & TG, got wa=%d tg=%d", len(waNotifier.events), len(tgNotifier.events))
	}
	upMsg := waNotifier.events[1].Message
	for _, want := range []string{
		"[AsyaRaya.Net] Perangkat Online Kembali",
		"Perangkat: OLT-E-CDATA-01",
		"Jenis: OLT",
		"Lama Downtime: 14m 30d",
		"Mulai Down: 31 Des 2026 08.15 WIB",
		"Waktu Pulih:",
	} {
		if !strings.Contains(upMsg, want) {
			t.Fatalf("expected %q in device recovery message:\n%s", want, upMsg)
		}
	}
}
