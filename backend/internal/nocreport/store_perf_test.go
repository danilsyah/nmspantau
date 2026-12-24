package nocreport

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestBackgroundRefreshNonBlockingAndThrottled(t *testing.T) {
	now := time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)
	store := NewMySQLStore(nil)
	store.nowFn = func() time.Time { return now }
	store.refreshCooldown = 2 * time.Minute

	started := make(chan struct{}, 2)
	release := make(chan struct{})
	var calls atomic.Int32
	store.refreshFn = func(_ context.Context, daysBack int) error {
		if daysBack != 1 {
			t.Errorf("expected daysBack=1, got %d", daysBack)
		}
		calls.Add(1)
		started <- struct{}{}
		<-release
		return nil
	}

	// Seed cache so we verify completion invalidates stale cached reports.
	key := "monthly|day|2026-12-01|2026-12-31|0|"
	store.putCachedReport(key, Report{DeviceName: "cached"}, now)

	t0 := time.Now()
	if !store.triggerBackgroundRefresh(now) {
		t.Fatal("expected first background refresh to trigger")
	}
	if elapsed := time.Since(t0); elapsed > 50*time.Millisecond {
		t.Fatalf("triggerBackgroundRefresh blocked caller for %v", elapsed)
	}
	<-started

	// Concurrent trigger while in-flight must be coalesced.
	if store.triggerBackgroundRefresh(now) {
		t.Fatal("expected in-flight refresh to coalesce concurrent trigger")
	}

	close(release)
	store.refreshWG.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("expected exactly 1 refresh call, got %d", got)
	}
	if _, ok := store.getCachedReport(key, now); ok {
		t.Fatal("expected cache to be invalidated after background refresh succeeded")
	}

	// Within cooldown window: must not trigger again.
	now = now.Add(60 * time.Second)
	if store.triggerBackgroundRefresh(now) {
		t.Fatal("expected refresh to stay throttled inside cooldown window")
	}

	// Past cooldown window: must trigger again.
	now = now.Add(90 * time.Second)
	release = make(chan struct{})
	close(release)
	if !store.triggerBackgroundRefresh(now) {
		t.Fatal("expected refresh to trigger after cooldown elapsed")
	}
	<-started
	store.refreshWG.Wait()
	if got := calls.Load(); got != 2 {
		t.Fatalf("expected 2 total refresh calls, got %d", got)
	}
}

func TestReportCacheTTLAndInvalidation(t *testing.T) {
	now := time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)
	store := NewMySQLStore(nil)
	store.cacheTTL = 30 * time.Second
	store.cacheMaxEntries = 2

	keyA := "monthly|day|2026-12-01|2026-12-31|0|"
	store.putCachedReport(keyA, Report{DeviceName: "A"}, now)

	if got, ok := store.getCachedReport(keyA, now.Add(15*time.Second)); !ok || got.DeviceName != "A" {
		t.Fatalf("expected cache hit within TTL, got ok=%v report=%+v", ok, got)
	}
	if _, ok := store.getCachedReport(keyA, now.Add(30*time.Second)); ok {
		t.Fatal("expected cache miss at TTL boundary")
	}

	// Bounded cache eviction when full.
	store.putCachedReport("k1", Report{DeviceName: "1"}, now)
	store.putCachedReport("k2", Report{DeviceName: "2"}, now)
	store.putCachedReport("k3", Report{DeviceName: "3"}, now)
	if got, ok := store.getCachedReport("k3", now.Add(time.Second)); !ok || got.DeviceName != "3" {
		t.Fatalf("expected latest entry k3 to survive eviction, got ok=%v", ok)
	}

	store.InvalidateCache()
	if _, ok := store.getCachedReport("k3", now.Add(time.Second)); ok {
		t.Fatal("expected cache empty after InvalidateCache")
	}
}

func TestMergeBucketMapDeterministic(t *testing.T) {
	dst := map[string]*bucketAcc{
		"2026-12-24": {key: "2026-12-24", samples: 100, reachable: 99, maxPPPoE: 400},
	}
	src := map[string]*bucketAcc{
		"2026-12-24": {key: "2026-12-24", rxSum: 1_000_000, rxDays: 1, maxPPPoE: 520, incidents: 4},
		"2026-12-23": {key: "2026-12-23", txSum: 500_000, txDays: 1},
	}

	mergeBucketMap(dst, src)

	d24 := dst["2026-12-24"]
	if d24 == nil || d24.samples != 100 || d24.reachable != 99 || d24.rxDays != 1 || d24.maxPPPoE != 520 || d24.incidents != 4 {
		t.Fatalf("unexpected merged bucket for 2026-12-24: %+v", d24)
	}
	d23 := dst["2026-12-23"]
	if d23 == nil || d23.txSum != 500_000 || d23.txDays != 1 {
		t.Fatalf("unexpected merged bucket for 2026-12-23: %+v", d23)
	}
}

func TestFinalizeSeriesNullLatencyOnFullPingOutage(t *testing.T) {
	series := finalizeSeries(map[string]*bucketAcc{
		"2026-12-15": {
			key:           "2026-12-15",
			samples:       16,
			reachable:     0,
			pingChecks:    12,
			pingLatSum:    0,
			pingLatWeight: 0, // 100% outage -> NULL avg_latency_ms in rollup
			pingLossSum:   1200,
		},
		"2026-12-17": {
			key:           "2026-12-17",
			samples:       100,
			reachable:     99,
			pingChecks:    10,
			pingLatSum:    120,
			pingLatWeight: 8, // 8 reachable checks averaged 15ms; 2 failed checks
			pingLossSum:   200,
		},
	}, "day")

	if len(series) != 2 {
		t.Fatalf("expected 2 buckets, got %d", len(series))
	}
	outage := series[0]
	if outage.AvgLatencyMs != nil {
		t.Fatalf("expected nil AvgLatencyMs on 100%% outage day, got %.2f", *outage.AvgLatencyMs)
	}
	if outage.AvgPacketLoss == nil || *outage.AvgPacketLoss != 100 {
		t.Fatalf("expected 100%% packet loss on outage day, got %v", outage.AvgPacketLoss)
	}

	partial := series[1]
	if partial.AvgLatencyMs == nil || *partial.AvgLatencyMs != 15 {
		t.Fatalf("expected 15.0ms weighted by pingLatWeight (8), got %v", partial.AvgLatencyMs)
	}
	if partial.AvgPacketLoss == nil || *partial.AvgPacketLoss != 20 {
		t.Fatalf("expected 20%% packet loss, got %v", partial.AvgPacketLoss)
	}
}

func TestStabilityInfraWeightExcludesVPNTunnels(t *testing.T) {
	store := NewMySQLStore(nil)
	raw := stabilityScanResult{
		totalIncidents: 16,
		offlineEvents:  8,
		onlineEvents:   8,
		offlineByDay:   map[string]int{"2026-12-24": 8},
		activeDays:     map[string]struct{}{"2026-12-24": {}},
		bySubject: map[string]*stabilitySubjectAcc{
			"6:interface:TOPSETTING-VPN": {
				item: UnstableSubject{
					DeviceID: 6, DeviceName: "RO-X86", Category: "interface",
					SubjectKey: "TOPSETTING-VPN", SubjectName: "TOPSETTING-VPN",
					Transitions: 10, OfflineCount: 5, OnlineCount: 5,
				},
				dailyCounts: map[string]int{"2026-12-24": 10},
			},
			"15:interface:ether6": {
				item: UnstableSubject{
					DeviceID: 15, DeviceName: "SW-DISTRIBUSI", Category: "interface",
					SubjectKey: "ether6", SubjectName: "ether6",
					Transitions: 4, OfflineCount: 2, OnlineCount: 2,
				},
				dailyCounts: map[string]int{"2026-12-24": 4},
			},
		},
	}

	buckets := map[string]*bucketAcc{}
	ensure := func(d string) *bucketAcc {
		if buckets[d] == nil {
			buckets[d] = &bucketAcc{key: d}
		}
		return buckets[d]
	}

	stab := store.finalizeStabilityMetrics(
		context.Background(), 0, raw, ensure,
		map[string]struct{}{"2026-12-24": {}},
		SubscriberQuality{AvgPPPoE: 500, ONUTotal: 150},
	)

	// TOPSETTING-VPN still counts toward total flapping, but MUST NOT trigger 3x core infra flapping.
	if stab.AvgDailyFlapping != 1.0 {
		t.Fatalf("expected AvgDailyFlapping=1.0, got %.1f", stab.AvgDailyFlapping)
	}
	if stab.AvgDailyInfraFlapping != 0.0 {
		t.Fatalf("expected VPN tunnel NOT to count as core infra flapping, got %.1f", stab.AvgDailyInfraFlapping)
	}
	// Physical ether6 MUST count as core infra intermittent.
	if stab.AvgDailyInfraIntermittent != 1.0 {
		t.Fatalf("expected physical ether6 to count as core infra intermittent=1.0, got %.1f", stab.AvgDailyInfraIntermittent)
	}
}
