package alert

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"nmsjaringanku/backend/internal/appsettings"
	"nmsjaringanku/backend/internal/subscribers"
)

type fakeSubDropStore struct {
	candidates []subscribers.DropCandidate
}

func (f *fakeSubDropStore) SyncDevice(context.Context, int64, time.Time, []subscribers.SessionInput) error {
	return nil
}
func (f *fakeSubDropStore) PruneStaleSessions(context.Context, time.Time) (int64, error) {
	return 0, nil
}
func (f *fakeSubDropStore) PruneCountsBefore(context.Context, time.Time) (int64, error) {
	return 0, nil
}
func (f *fakeSubDropStore) Snapshot(context.Context, subscribers.Filter) (subscribers.Snapshot, error) {
	return subscribers.Snapshot{}, nil
}
func (f *fakeSubDropStore) Summary(context.Context) (subscribers.Summary, error) {
	return subscribers.Summary{}, nil
}
func (f *fakeSubDropStore) EvaluateDropCandidates(context.Context, time.Duration, time.Duration) ([]subscribers.DropCandidate, error) {
	return f.candidates, nil
}

type fakeSubAlertSettings struct {
	settings appsettings.SubscriberAlertSettings
}

func (f fakeSubAlertSettings) GetSubscriberAlert(context.Context) (appsettings.SubscriberAlertSettings, error) {
	return f.settings, nil
}

func TestSubscriberDropWorkerDropRecoveryAndCooldown(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	subStore := &fakeSubDropStore{}
	alertStore := &fakeStore{}
	wa := &fakeNotifier{}
	tg := &fakeNotifier{}
	settings := &fakeSubAlertSettings{
		settings: appsettings.SubscriberAlertSettings{
			Enabled:     true,
			DropPercent: 20,
			MinSessions: 10,
		},
	}

	worker := NewSubscriberDropWorker(subStore, alertStore, wa, slog.New(slog.NewTextHandler(io.Discard, nil)), SubscriberDropWorkerOptions{
		Cooldown:         30 * time.Minute,
		SettingsReader:   settings,
		TelegramNotifier: tg,
	})
	worker.nowFn = func() time.Time { return now }

	// Below minSessions (8 -> 5 is 37.5% drop, must NOT fire)
	subStore.candidates = []subscribers.DropCandidate{
		{DeviceID: 6, DeviceName: "RO-X86", ServiceType: subscribers.ServiceHotspot, CurrentCount: 5, PeakCount: 8, RecordedAt: now},
	}
	worker.RunOnce(context.Background())
	if len(wa.events) != 0 {
		t.Fatalf("expected 0 alerts below minSessions, got %d", len(wa.events))
	}

	// Valid PPPoE mass drop (100 -> 75 = 25% drop >= 20%)
	subStore.candidates = []subscribers.DropCandidate{
		{DeviceID: 6, DeviceName: "RO-X86", ServiceType: subscribers.ServicePPPoE, CurrentCount: 75, PeakCount: 100, RecordedAt: now},
	}
	worker.RunOnce(context.Background())
	if len(wa.events) != 1 || len(tg.events) != 1 {
		t.Fatalf("expected 1 drop alert on WA and TG, got wa=%d tg=%d", len(wa.events), len(tg.events))
	}
	if wa.events[0].Status != StatusOffline || !strings.Contains(wa.events[0].Message, "Penurunan Massal PPPoE") {
		t.Fatalf("unexpected drop alert: %+v", wa.events[0])
	}

	// Still down (80/100 = 80% < 90%): no duplicate drop, no recovery yet
	now = now.Add(2 * time.Minute)
	subStore.candidates[0].CurrentCount = 80
	worker.RunOnce(context.Background())
	if len(wa.events) != 1 {
		t.Fatalf("expected still 1 alert before recovery, got %d", len(wa.events))
	}

	// Recovered (92/100 = 92% >= 90%): sends recovery notice
	now = now.Add(5 * time.Minute)
	subStore.candidates[0].CurrentCount = 92
	worker.RunOnce(context.Background())
	if len(wa.events) != 2 || wa.events[1].Status != StatusOnline || !strings.Contains(wa.events[1].Message, "Pulih") {
		t.Fatalf("expected recovery alert, got %+v", wa.events)
	}

	// Another drop within 30m cooldown: suppressed
	now = now.Add(5 * time.Minute)
	subStore.candidates[0] = subscribers.DropCandidate{
		DeviceID: 6, DeviceName: "RO-X86", ServiceType: subscribers.ServicePPPoE, CurrentCount: 60, PeakCount: 92, RecordedAt: now,
	}
	worker.RunOnce(context.Background())
	if len(wa.events) != 2 {
		t.Fatalf("expected second drop suppressed during 30m cooldown, got %d", len(wa.events))
	}

	// After 30m cooldown elapsed: triggers again
	now = now.Add(30 * time.Minute)
	worker.RunOnce(context.Background())
	if len(wa.events) != 3 || wa.events[2].Status != StatusOffline {
		t.Fatalf("expected drop alert after cooldown, got %d", len(wa.events))
	}
}
