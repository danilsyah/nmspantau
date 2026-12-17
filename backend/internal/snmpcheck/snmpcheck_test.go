package snmpcheck

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestFormatUptime(t *testing.T) {
	tests := []struct {
		name  string
		ticks uint32
		want  string
	}{
		{name: "days", ticks: 10_800_000, want: "1d 6h 0m"},
		{name: "hours", ticks: 4_380_000, want: "12h 10m"},
		{name: "minutes", ticks: 180_000, want: "30m"},
		{name: "seconds", ticks: 1_234, want: "12s"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := formatUptime(test.ticks); got != test.want {
				t.Fatalf("formatUptime(%d) = %q, want %q", test.ticks, got, test.want)
			}
		})
	}
}

func TestTestRejectsUnsupportedTargets(t *testing.T) {
	checker := New(time.Second)

	v3 := checker.Test(context.Background(), Target{Host: "10.10.10.1", Port: 161, Community: "public", Version: "v3"})
	if v3.Reachable {
		t.Fatal("expected v3 target to be unreachable")
	}

	invalidIP := checker.Test(context.Background(), Target{Host: "nope", Port: 161, Community: "public", Version: "v2c"})
	if invalidIP.Reachable {
		t.Fatal("expected invalid IP target to be unreachable")
	}

	invalidPort := checker.Test(context.Background(), Target{Host: "10.10.10.1", Port: 0, Community: "public", Version: "v2c"})
	if invalidPort.Reachable {
		t.Fatal("expected invalid port target to be unreachable")
	}

	emptyCommunity := checker.Test(context.Background(), Target{Host: "10.10.10.1", Port: 161, Community: " ", Version: "v2c"})
	if emptyCommunity.Reachable {
		t.Fatal("expected empty community target to be unreachable")
	}
}

func TestFriendlyError(t *testing.T) {
	timeout := friendlyError(errors.New("request timeout (after 1 retries)"))
	if timeout != "Tidak ada respons SNMP. Periksa IP, port, community string, dan aturan firewall." {
		t.Fatalf("unexpected timeout message: %q", timeout)
	}

	auth := friendlyError(errors.New("unknown community name"))
	if auth != "Perangkat menolak kredensial SNMP. Periksa community string." {
		t.Fatalf("unexpected auth message: %q", auth)
	}
}
