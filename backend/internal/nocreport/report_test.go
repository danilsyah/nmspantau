package nocreport

import (
	"strings"
	"testing"
	"time"
)

func TestResolvePeriodModes(t *testing.T) {
	now := time.Date(2026, 12, 21, 1, 0, 0, 0, time.UTC) // 08:00 WIB

	monthly, err := ResolvePeriod(Filter{Mode: ModeMonthly, Year: 2026, Month: 12}, now)
	if err != nil {
		t.Fatalf("monthly failed: %v", err)
	}
	if monthly.FromDate != "2026-12-01" || monthly.ToDate != "2026-12-31" || monthly.GroupBy != "day" {
		t.Fatalf("unexpected monthly period: %+v", monthly)
	}

	yearly, err := ResolvePeriod(Filter{Mode: ModeYearly, Year: 2026}, now)
	if err != nil {
		t.Fatalf("yearly failed: %v", err)
	}
	if yearly.FromDate != "2026-01-01" || yearly.ToDate != "2026-12-31" || yearly.GroupBy != "month" {
		t.Fatalf("unexpected yearly period: %+v", yearly)
	}

	rng, err := ResolvePeriod(Filter{Mode: ModeRange, From: "2026-12-10", To: "2026-12-20"}, now)
	if err != nil {
		t.Fatalf("range failed: %v", err)
	}
	if rng.DaysCount != 11 || rng.GroupBy != "day" {
		t.Fatalf("unexpected range: %+v", rng)
	}

	if _, err := ResolvePeriod(Filter{Mode: ModeRange, From: "2026-12-20", To: "2026-12-10"}, now); err == nil {
		t.Fatal("expected error when to < from")
	}
}

func TestComputeHealthScoreAndExports(t *testing.T) {
	up := 99.8
	lat := 18.5
	loss := 0.1
	health := ComputeHealthScore(
		InternetQuality{DeviceUptimePct: &up, AvgLatencyMs: &lat, AvgPacketLoss: &loss},
		SubscriberQuality{ONUTotal: 100, ONUOnline: 98, ONUOffline: 2, ONUWeakSignal: 3, ONUOnlinePct: 98},
		StabilitySummary{OfflineEvents: 4, FlappingSubjects: 0, IntermittentSubjects: 1},
		7,
	)
	if health.Grade != "A" || health.Score < 90 {
		t.Fatalf("expected Grade A (>=90), got %+v", health)
	}

	rep := Report{
		Period: ResolvedPeriod{Mode: ModeMonthly, Label: "Desember 2026", FromDate: "2026-12-01", ToDate: "2026-12-31"},
		Health: health,
		Series: []TrendBucket{{Bucket: "2026-12-20", Label: "20 Des", Incidents: 2}},
	}
	csvBytes, err := RenderCSV(rep)
	if err != nil || !strings.Contains(string(csvBytes), "LAPORAN KUALITAS JARINGAN NOC") {
		t.Fatalf("unexpected CSV output: err=%v", err)
	}
	msg := BuildSummaryMessage(rep, "AsyaRaya.Net", time.Now().UTC())
	if !strings.Contains(msg, "[AsyaRaya.Net]") || !strings.Contains(msg, "Desember 2026") {
		t.Fatalf("unexpected summary message: %s", msg)
	}
}
