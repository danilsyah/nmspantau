package subscribers

import (
	"testing"
	"time"
)

func TestParseRouterOSUptime(t *testing.T) {
	tests := []struct {
		raw  string
		want uint64
	}{
		{"", 0},
		{"45s", 45},
		{"12m30s", 12*60 + 30},
		{"3h4m5s", 3*3600 + 4*60 + 5},
		{"2d3h4m5s", 2*86400 + 3*3600 + 4*60 + 5},
		{"1w2d3h4m5s", 9*86400 + 3*3600 + 4*60 + 5},
		{"00:15:30", 15*60 + 30},
		{"1d02:03:04", 86400 + 2*3600 + 3*60 + 4},
		{"2w1d00:00:10", 15*86400 + 10},
		{"1m2.5s", 62},
	}

	for _, tc := range tests {
		if got := ParseRouterOSUptime(tc.raw); got != tc.want {
			t.Errorf("ParseRouterOSUptime(%q) = %d, want %d", tc.raw, got, tc.want)
		}
	}
}

func TestAggregateTrendBucketsAndGaps(t *testing.T) {
	t0 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	rows := []rawCountRow{
		{DeviceID: 1, RecordedAt: t0.Add(5 * time.Second), PPPoECount: 100, HotspotCount: 20},
		{DeviceID: 2, RecordedAt: t0.Add(12 * time.Second), PPPoECount: 50, HotspotCount: 10},
		// Latest sample in same bucket for device 1 replaces earlier one:
		{DeviceID: 1, RecordedAt: t0.Add(25 * time.Second), PPPoECount: 102, HotspotCount: 21},
		// Gap of 10 minutes (unreachable), then resumes:
		{DeviceID: 1, RecordedAt: t0.Add(10 * time.Minute), PPPoECount: 95, HotspotCount: 18},
	}

	points := aggregateTrend(rows, 30)
	if len(points) != 2 {
		t.Fatalf("expected 2 trend buckets, got %d: %+v", len(points), points)
	}
	if points[0].PPPoECount != 152 || points[0].HotspotCount != 31 || points[0].TotalCount != 183 {
		t.Fatalf("unexpected first bucket: %+v", points[0])
	}
	if points[1].PPPoECount != 95 || points[1].HotspotCount != 18 || points[1].TotalCount != 113 {
		t.Fatalf("unexpected second bucket: %+v", points[1])
	}
}

func TestBuildSessionBatchArgs(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	rx := uint64(120000)
	placeholders, args := buildSessionBatchArgs(6, now, []SessionInput{
		{
			ServiceType:   ServicePPPoE,
			SessionKey:    "user1",
			Username:      "user1",
			IPAddress:     "10.0.0.2",
			CallerID:      "AA:BB:CC:DD:EE:FF",
			UptimeSeconds: 120,
			StartedAt:     now.Add(-2 * time.Minute),
			RxBps:         &rx,
		},
		{
			ServiceType:   ServiceHotspot,
			SessionKey:    "hs1@11:22:33:44:55:66",
			Username:      "hs1",
			IPAddress:     "192.168.10.5",
			CallerID:      "11:22:33:44:55:66",
			UptimeSeconds: 30,
			StartedAt:     now.Add(-30 * time.Second),
		},
	})

	want := "(?,?,?,?,?,?,?,?,?,?,?),(?,?,?,?,?,?,?,?,?,?,?)"
	if placeholders != want {
		t.Fatalf("placeholders = %q, want %q", placeholders, want)
	}
	if len(args) != 22 {
		t.Fatalf("len(args) = %d, want 22", len(args))
	}
	if args[8] != uint64(120000) || args[9] != nil {
		t.Fatalf("unexpected bps args: rx=%v tx=%v", args[8], args[9])
	}
}
