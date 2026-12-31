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
		DeviceDowntimes: []DeviceDowntimeReport{
			{
				DeviceID: 6, DeviceName: "RO-X86", DeviceType: "router", IPAddress: "10.0.0.1",
				CurrentStatus: "online", TotalSamples: 1000, OfflineSamples: 4,
				UptimePct: &up, DownCount: 2, DowntimeSeconds: 185,
			},
		},
		Series: []TrendBucket{{Bucket: "2026-12-20", Label: "20 Des", Incidents: 2}},
	}
	csvBytes, err := RenderCSV(rep)
	if err != nil || !strings.Contains(string(csvBytes), "LAPORAN KUALITAS JARINGAN NOC") ||
		!strings.Contains(string(csvBytes), "REKAP DOWNTIME PER PERANGKAT") ||
		!strings.Contains(string(csvBytes), "RO-X86,ROUTER,10.0.0.1,online,99.80,2,185,3m 5d") {
		t.Fatalf("unexpected CSV output: err=%v\n%s", err, string(csvBytes))
	}
	msg := BuildSummaryMessage(rep, "AsyaRaya.Net", time.Now().UTC())
	if !strings.Contains(msg, "[AsyaRaya.Net]") || !strings.Contains(msg, "Desember 2026") ||
		!strings.Contains(msg, "Downtime Perangkat: 2× down (total off 3m 5d)") {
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

func TestComputeHealthScoreRedistributesWeightsWithoutInternetPing(t *testing.T) {
	// OLT-only report: no router ping checks (TotalPingChecks=0, AvgPacketLoss=nil),
	// should weight Availability 40% / Stability 35% / Optical 25% instead of inflating
	// score with a 30% Internet=100 phantom pillar.
	oltUptime := 98.16 // availability = 90.8
	snmpLat := 51.5    // SNMP poll latency must NOT penalize internetScore
	oltHealth := ComputeHealthScore(
		InternetQuality{DeviceUptimePct: &oltUptime, AvgLatencyMs: &snmpLat, TotalPingChecks: 0},
		SubscriberQuality{ONUTotal: 94, ONUOnline: 86, ONUOffline: 8, ONUWeakSignal: 3},
		StabilitySummary{ActiveDays: 10, PopulationBase: 94, AvgDailyFlapping: 1.6, AvgDailyIntermittent: 2.3},
		10,
	)
	// Expected: 90.8*0.40 + 62.0*0.35 + 84.0*0.25 = 36.32 + 21.70 + 21.00 = 79.0 (Grade C)
	if oltHealth.Score < 78.5 || oltHealth.Score > 79.5 || oltHealth.Grade != "C" {
		t.Fatalf("expected OLT score ~79.0 (Grade C), got %.1f (%s) breakdown=%+v",
			oltHealth.Score, oltHealth.Grade, oltHealth.Breakdown)
	}

	// Switch-only report: no router ping checks and no ONUs,
	// should weight Availability 55% / Stability 45% and ignore SNMP poll latency.
	swUptime := 99.96 // availability = 99.8
	swHealth := ComputeHealthScore(
		InternetQuality{DeviceUptimePct: &swUptime, AvgLatencyMs: &snmpLat, TotalPingChecks: 0},
		SubscriberQuality{},
		StabilitySummary{
			ActiveDays: 10, PopulationBase: 20,
			AvgDailyIntermittent: 0.2, AvgDailyInfraIntermittent: 0.2,
		},
		10,
	)
	// Stability = 100 - (0.6/20*100)*6.5 = 80.5 -> 99.8*0.55 + 80.5*0.45 = 54.89 + 36.225 = 91.1
	if swHealth.Score < 90.8 || swHealth.Score > 91.4 || swHealth.Grade != "A" {
		t.Fatalf("expected Switch score ~91.1 (Grade A), got %.1f (%s) breakdown=%+v",
			swHealth.Score, swHealth.Grade, swHealth.Breakdown)
	}
}
