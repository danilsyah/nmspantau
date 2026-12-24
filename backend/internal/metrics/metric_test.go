package metrics

import (
	"testing"
	"time"
)

func TestComputeThroughputBps(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(30 * time.Second)

	prev := uint64(1_000_000)
	curr := uint64(1_375_000) // +375,000 bytes in 30s = 12,500 B/s = 100,000 bps

	got := ComputeThroughputBps(&prev, &curr, t0, t1)
	if got == nil {
		t.Fatal("expected computed bps, got nil")
	}
	if *got != 100_000 {
		t.Fatalf("expected 100000 bps, got %d", *got)
	}
}

func TestComputeThroughputBpsGuards(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(30 * time.Second)
	a := uint64(500)
	b := uint64(200)

	if got := ComputeThroughputBps(nil, &a, t0, t1); got != nil {
		t.Fatalf("expected nil when prev is nil, got %d", *got)
	}
	if got := ComputeThroughputBps(&a, nil, t0, t1); got != nil {
		t.Fatalf("expected nil when curr is nil, got %d", *got)
	}
	if got := ComputeThroughputBps(&a, &b, t0, t1); got != nil {
		t.Fatalf("expected nil on counter reset, got %d", *got)
	}
	if got := ComputeThroughputBps(&b, &a, t0, t0); got != nil {
		t.Fatalf("expected nil when elapsed is zero, got %d", *got)
	}
}

func TestBuildInterfaceBatchArgs(t *testing.T) {
	fallback := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	recorded := time.Date(2026, 12, 20, 9, 59, 30, 0, time.UTC)
	inOct := uint64(1234)
	rx := uint64(50000)

	placeholders, args := buildInterfaceBatchArgs([]InterfaceRecordInput{
		{
			DeviceID:   6,
			Name:       "ether1",
			RecordedAt: recorded,
			InOctets:   &inOct,
			RxBps:      &rx,
			Status:     "up",
			CallerID:   "  AA:BB:CC:DD:EE:FF  ",
		},
		{
			DeviceID: 6,
			Name:     "<pppoe-user1>",
		},
	}, fallback)

	wantPlaceholders := "(?,?,?,?,?,?,?,?,?),(?,?,?,?,?,?,?,?,?)"
	if placeholders != wantPlaceholders {
		t.Fatalf("placeholders = %q, want %q", placeholders, wantPlaceholders)
	}
	if len(args) != 18 {
		t.Fatalf("len(args) = %d, want 18", len(args))
	}
	if args[2] != recorded {
		t.Fatalf("first recordedAt = %v, want %v", args[2], recorded)
	}
	if args[8] != "AA:BB:CC:DD:EE:FF" {
		t.Fatalf("trimmed callerID = %q, want %q", args[8], "AA:BB:CC:DD:EE:FF")
	}
	if args[11] != fallback {
		t.Fatalf("second fallback recordedAt = %v, want %v", args[11], fallback)
	}
	if args[16] != nil {
		t.Fatalf("empty status should encode as nil, got %v", args[16])
	}
}

func TestIsDynamicPPPoEInterface(t *testing.T) {
	dynamic := []string{"<pppoe-user1>", "  <PPPoE-220budi> ", "pppoe-out1", "pppoe-s99"}
	for _, name := range dynamic {
		if !IsDynamicPPPoEInterface(name) {
			t.Errorf("expected %q to be classified as dynamic PPPoE", name)
		}
	}

	keep := []string{
		"ether1-isp", "sfp-sfpplus1", "vlan101-PPPOE", "bridge-pppoe",
		"epon 0/1/1", "ge 0/0/1", "xge 0/0/2", "wlan1",
	}
	for _, name := range keep {
		if IsDynamicPPPoEInterface(name) {
			t.Errorf("expected %q NOT to be classified as dynamic PPPoE", name)
		}
	}
}
