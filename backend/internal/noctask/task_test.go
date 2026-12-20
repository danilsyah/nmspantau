package noctask

import (
	"testing"
	"time"
)

func TestInputValidationAndDefaults(t *testing.T) {
	in := Input{Title: "  Cek redaman ODP 04  "}
	in.Normalize()
	if err := in.Validate(); err != nil {
		t.Fatalf("expected valid input, got %v", err)
	}
	if in.Status != StatusTodo || in.Priority != PriorityMedium || in.Category != CategoryOutage {
		t.Fatalf("unexpected defaults: %+v", in)
	}

	bad := Input{Title: "ok", Status: "invalid", Priority: "urgent"}
	bad.Normalize()
	err := bad.Validate()
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestIsOverdue(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	if !IsOverdue(StatusTodo, &past, now) {
		t.Fatal("expected todo past due to be overdue")
	}
	if IsOverdue(StatusDone, &past, now) {
		t.Fatal("done task should not be overdue")
	}
	if IsOverdue(StatusInProgress, &future, now) {
		t.Fatal("future due task should not be overdue")
	}
}
