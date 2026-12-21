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

func TestStabilityScorePopulationAndInfraWeighting(t *testing.T) {
	up := 99.6
	lat := 12.0
	loss := 0.7
	sub := SubscriberQuality{AvgPPPoE: 515, ONUTotal: 150, ONUOnline: 141, ONUOffline: 9, ONUWeakSignal: 8, ONUOnlinePct: 94}

	// Realistic production scale: ~3.3 flapping/day and ~5.8 intermittent/day across 665 connections
	// should score healthy (~85-90), not 0.
	prodLike := ComputeHealthScore(
		InternetQuality{DeviceUptimePct: &up, AvgLatencyMs: &lat, AvgPacketLoss: &loss},
		sub,
		StabilitySummary{
			ActiveDays:           6,
			PopulationBase:       665,
			AvgDailyFlapping:     3.3,
			AvgDailyIntermittent: 5.8,
		},
		6,
	)
	if prodLike.Breakdown.Internet < 90 {
		t.Fatalf("expected strict internet score >= 90 for 0.7%% loss, got %.1f", prodLike.Breakdown.Internet)
	}
	if prodLike.Breakdown.Stability < 82 || prodLike.Breakdown.Stability > 92 {
		t.Fatalf("expected realistic stability score 82-92, got %.1f", prodLike.Breakdown.Stability)
	}

	// Physical interface flapping should penalize significantly harder (3x) than customer flapping.
	infraHit := ComputeHealthScore(
		InternetQuality{DeviceUptimePct: &up, AvgLatencyMs: &lat, AvgPacketLoss: &loss},
		sub,
		StabilitySummary{
			ActiveDays:            6,
			PopulationBase:        665,
			AvgDailyFlapping:      3.3,
			AvgDailyInfraFlapping: 3.3,
			AvgDailyIntermittent:  5.8,
		},
		6,
	)
	if infraHit.Breakdown.Stability >= prodLike.Breakdown.Stability-10 {
		t.Fatalf("expected infra flapping (3x) to score much lower: infra=%.1f vs customer=%.1f",
			infraHit.Breakdown.Stability, prodLike.Breakdown.Stability)
	}
}

func TestReportableInterfaceFilterAndNaturalSort(t *testing.T) {
	allowed := []string{
		"ether1-isp", "ether10", "ether2-distribusi", "sfp-sfpplus1",
		"epon 0/1/1", "ge 0/0/1", "xge 0/0/2",
		"vlan101-HOTSPOT", "vlan102-PPPOE", "bridge-dist",
	}
	for _, name := range allowed {
		if !IsReportableInterfaceName(name) {
			t.Fatalf("expected %q to be reportable", name)
		}
	}
	excluded := []string{"TOPSETTING-VPN", "<pppoe-pelanggan1>", "pppoe-out1", "lo", "wg0"}
	for _, name := range excluded {
		if IsReportableInterfaceName(name) {
			t.Fatalf("expected %q to be excluded", name)
		}
	}

	unsorted := []string{"ether10", "ether2", "ether1-isp", "sfp-sfpplus2", "sfp-sfpplus1"}
	NaturalSortStrings(unsorted)
	want := []string{"ether1-isp", "ether2", "ether10", "sfp-sfpplus1", "sfp-sfpplus2"}
	for i := range want {
		if unsorted[i] != want[i] {
			t.Fatalf("natural sort mismatch at %d: got %v, want %v", i, unsorted, want)
		}
	}
}

func TestPickAutoUplinkInterface(t *testing.T) {
	// Router with bridge, distribution port, unused ISP port, and active ISP VLAN
	routerCandidates := []UplinkCandidate{
		{Name: "bridge-dist", MaxRxBps: 1_750_000_000, MaxTxBps: 1_690_000_000},
		{Name: "ether2-distribusi", MaxRxBps: 1_720_000_000, MaxTxBps: 910_000_000},
		{Name: "ether1-isp", MaxRxBps: 0, MaxTxBps: 0},
		{Name: "vlan2345-PMY", MaxRxBps: 1_519_000_000, MaxTxBps: 245_000_000},
		{Name: "vlan102-PPPOE", MaxRxBps: 116_000_000, MaxTxBps: 503_000_000},
	}
	if got := PickAutoUplinkInterface(routerCandidates); got != "vlan2345-PMY" {
		t.Fatalf("expected vlan2345-PMY, got %q", got)
	}

	// OLT with ge uplink and epon customer ports
	oltCandidates := []UplinkCandidate{
		{Name: "epon 0/1/1", MaxRxBps: 34_000_000, MaxTxBps: 175_000_000},
		{Name: "ge 0/0/1", MaxRxBps: 515_000_000, MaxTxBps: 133_000_000},
	}
	if got := PickAutoUplinkInterface(oltCandidates); got != "ge 0/0/1" {
		t.Fatalf("expected ge 0/0/1, got %q", got)
	}
}
