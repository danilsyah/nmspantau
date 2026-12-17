package alert

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"nmsjaringanku/backend/internal/anomaly"
	"nmsjaringanku/backend/internal/appsettings"
)

type fakeAnomalyStore struct {
	report anomaly.Report
}

func (f *fakeAnomalyStore) Report(context.Context, anomaly.Filter) (anomaly.Report, error) {
	return f.report, nil
}

func TestBuildAnomalyMessageWithBrand(t *testing.T) {
	at := time.Date(2026, 12, 17, 7, 5, 0, 0, time.UTC)
	rx := -28.40
	tx := 1.85

	onuMsg := BuildAnomalyMessageWithBrand(anomaly.Item{
		Category:      anomaly.CategoryONU,
		Severity:      anomaly.SeverityFlapping,
		DeviceName:    "OLT-E-CDATA-01",
		SubjectName:   "Rumah Pak Budi",
		PONPort:       "0/1/2",
		Identifier:    "e4:bd:4b:b1:fe:9a",
		CurrentStatus: "online",
		RxPowerDBm:    &rx,
		TxPowerDBm:    &tx,
		Reason:        "Flapping berat (10 transisi, 5× putus) · rata-rata jeda 10m 54d",
	}, anomaly.Window6h, "AsyaRaya.Net", at)

	for _, want := range []string{
		"🚨 [AsyaRaya.Net] Anomali Flapping · ONU",
		"🖥️ Perangkat: OLT-E-CDATA-01",
		"📡 Subjek: Rumah Pak Budi (PON 0/1/2)",
		"🔗 MAC Address: E4:BD:4B:B1:FE:9A",
		"📌 Status saat ini: 🟢 Online",
		"📶 Redaman: Rx -28.40 dBm | Tx 1.85 dBm",
		"📈 Indikasi: Flapping berat (10 transisi, 5× putus)",
		"⏱️ Rentang pantau: 6 jam terakhir",
		"🕒 Waktu: 17 Des 2026 14.05 WIB",
	} {
		if !strings.Contains(onuMsg, want) {
			t.Fatalf("ONU anomaly message %q missing %q", onuMsg, want)
		}
	}

	pppoeMsg := BuildAnomalyMessageWithBrand(anomaly.Item{
		Category:      anomaly.CategoryPPPoE,
		Severity:      anomaly.SeverityIntermittent,
		DeviceName:    "RO-X86",
		SubjectName:   "<pppoe-196sujadi>",
		Identifier:    "E0:1C:FC:F8:40:F1",
		CurrentStatus: "offline",
		Reason:        "Putus-sambung berulang (4 transisi, 2× putus)",
	}, anomaly.Window6h, "AsyaRaya.Net", at)

	for _, want := range []string{
		"⚠️ [AsyaRaya.Net] Anomali Intermittent · PPPoE",
		"🌐 Subjek: <pppoe-196sujadi>",
		"🏷️ Caller ID: E0:1C:FC:F8:40:F1",
		"📌 Status saat ini: 🔴 Offline",
	} {
		if !strings.Contains(pppoeMsg, want) {
			t.Fatalf("PPPoE anomaly message %q missing %q", pppoeMsg, want)
		}
	}
}

func TestAnomalyWorkerBaselineEscalationAndCooldown(t *testing.T) {
	now := time.Date(2026, 12, 17, 7, 0, 0, 0, time.UTC)
	existingItem := anomaly.Item{
		Category:      anomaly.CategoryONU,
		Severity:      anomaly.SeverityIntermittent,
		DeviceID:      16,
		DeviceName:    "OLT-E-CDATA-01",
		SubjectKey:    "onu-6",
		SubjectName:   "epon 0/1/2 onu 6",
		Identifier:    "E4:BD:4B:B1:FE:9A",
		CurrentStatus: "online",
		Transitions:   3,
		OfflineCount:  2,
		Reason:        "Putus-sambung berulang (3 transisi, 2× putus)",
		LastEventAt:   now.Add(-10 * time.Minute),
	}

	anomalyStore := &fakeAnomalyStore{
		report: anomaly.Report{
			Window: anomaly.Window6h,
			Items:  []anomaly.Item{existingItem},
		},
	}
	alertStore := &fakeStore{}
	waNotifier := &fakeNotifier{}
	tgNotifier := &fakeNotifier{}

	worker := NewAnomalyWorker(
		anomalyStore,
		alertStore,
		waNotifier,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		AnomalyWorkerOptions{
			Window:           anomaly.Window6h,
			Cooldown:         time.Hour,
			TelegramNotifier: tgNotifier,
			BrandReader:      &stubBrandReader{settings: appsettings.Settings{BrandName: "AsyaRaya.Net"}},
		},
	)
	worker.nowFn = func() time.Time { return now }
	ctx := context.Background()

	// 1. Initial baseline caches pre-existing anomalies without replaying alerts.
	worker.RunOnce(ctx)
	if len(alertStore.events) != 0 || len(tgNotifier.events) != 0 {
		t.Fatalf("expected no alerts on initial baseline, got %d", len(alertStore.events))
	}

	// 2. New PPPoE intermittent anomaly triggers WA + Telegram alert immediately.
	now = now.Add(2 * time.Minute)
	newPPPoE := anomaly.Item{
		Category:      anomaly.CategoryPPPoE,
		Severity:      anomaly.SeverityIntermittent,
		DeviceID:      6,
		DeviceName:    "RO-X86",
		SubjectKey:    "<pppoe-196sujadi>",
		SubjectName:   "<pppoe-196sujadi>",
		Identifier:    "E0:1C:FC:F8:40:F1",
		CurrentStatus: "offline",
		Transitions:   3,
		OfflineCount:  2,
		Reason:        "Putus-sambung berulang (3 transisi, 2× putus)",
		LastEventAt:   now,
	}
	anomalyStore.report.Items = []anomaly.Item{existingItem, newPPPoE}
	worker.RunOnce(ctx)
	if len(alertStore.events) != 1 || len(waNotifier.events) != 1 || len(tgNotifier.events) != 1 {
		t.Fatalf("expected 1 anomaly alert on both channels, got store=%d wa=%d tg=%d",
			len(alertStore.events), len(waNotifier.events), len(tgNotifier.events))
	}
	if alertStore.events[0].Source != SourceAnomaly || alertStore.events[0].Status != StatusAnomaly {
		t.Fatalf("unexpected anomaly event metadata: %+v", alertStore.events[0])
	}

	// 3. Another transition on the same PPPoE within cooldown at same severity is suppressed.
	now = now.Add(5 * time.Minute)
	newPPPoE.Transitions = 4
	newPPPoE.LastEventAt = now
	anomalyStore.report.Items = []anomaly.Item{existingItem, newPPPoE}
	worker.RunOnce(ctx)
	if len(alertStore.events) != 1 {
		t.Fatalf("expected cooldown to suppress duplicate alert, got %d", len(alertStore.events))
	}

	// 4. Escalation from intermittent -> flapping fires immediately even inside cooldown.
	now = now.Add(5 * time.Minute)
	newPPPoE.Severity = anomaly.SeverityFlapping
	newPPPoE.Transitions = 6
	newPPPoE.LastEventAt = now
	anomalyStore.report.Items = []anomaly.Item{existingItem, newPPPoE}
	worker.RunOnce(ctx)
	if len(alertStore.events) != 2 {
		t.Fatalf("expected escalation alert, got %d", len(alertStore.events))
	}
	if !strings.Contains(tgNotifier.events[1].Message, "Anomali Flapping · PPPoE") {
		t.Fatalf("unexpected escalation message: %q", tgNotifier.events[1].Message)
	}

	// 5. After cooldown expires with a new transition, another alert is permitted.
	now = now.Add(61 * time.Minute)
	newPPPoE.Transitions = 8
	newPPPoE.LastEventAt = now
	anomalyStore.report.Items = []anomaly.Item{existingItem, newPPPoE}
	worker.RunOnce(ctx)
	if len(alertStore.events) != 3 {
		t.Fatalf("expected alert after cooldown with new transition, got %d", len(alertStore.events))
	}
}
