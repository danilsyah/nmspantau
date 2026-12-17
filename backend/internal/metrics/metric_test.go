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
