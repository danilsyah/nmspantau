package anomaly

import (
	"strings"
	"testing"
	"time"
)

func TestAggregateDetectsFlappingAndIntermittentOnly(t *testing.T) {
	base := time.Date(2026, 12, 17, 4, 0, 0, 0, time.UTC)
	now := base.Add(2 * time.Hour)
	weakRx := -28.45
	tx := 1.85

	events := []RawEvent{
		// ONU flapping (6 transitions, every 5 minutes)
		{DeviceID: 16, DeviceName: "OLT-1", SubjectType: "onu", SubjectKey: "onu-6", SubjectName: "epon 0/1/2 onu 6", Status: "offline", CreatedAt: base},
		{DeviceID: 16, DeviceName: "OLT-1", SubjectType: "onu", SubjectKey: "onu-6", SubjectName: "epon 0/1/2 onu 6", Status: "online", CreatedAt: base.Add(5 * time.Minute)},
		{DeviceID: 16, DeviceName: "OLT-1", SubjectType: "onu", SubjectKey: "onu-6", SubjectName: "epon 0/1/2 onu 6", Status: "offline", CreatedAt: base.Add(10 * time.Minute)},
		{DeviceID: 16, DeviceName: "OLT-1", SubjectType: "onu", SubjectKey: "onu-6", SubjectName: "epon 0/1/2 onu 6", Status: "online", CreatedAt: base.Add(15 * time.Minute)},
		{DeviceID: 16, DeviceName: "OLT-1", SubjectType: "onu", SubjectKey: "onu-6", SubjectName: "epon 0/1/2 onu 6", Status: "offline", CreatedAt: base.Add(20 * time.Minute)},
		{DeviceID: 16, DeviceName: "OLT-1", SubjectType: "onu", SubjectKey: "onu-6", SubjectName: "epon 0/1/2 onu 6", Status: "online", CreatedAt: base.Add(25 * time.Minute)},

		// PPPoE intermittent (3 transitions)
		{DeviceID: 6, DeviceName: "RO-X86", SubjectType: "interface", SubjectKey: "<pppoe-196sujadi>", SubjectName: "<pppoe-196sujadi>", Status: "offline", CreatedAt: base.Add(10 * time.Minute)},
		{DeviceID: 6, DeviceName: "RO-X86", SubjectType: "interface", SubjectKey: "<pppoe-196sujadi>", SubjectName: "<pppoe-196sujadi>", Status: "online", CreatedAt: base.Add(30 * time.Minute)},
		{DeviceID: 6, DeviceName: "RO-X86", SubjectType: "interface", SubjectKey: "<pppoe-196sujadi>", SubjectName: "<pppoe-196sujadi>", Status: "offline", CreatedAt: base.Add(50 * time.Minute)},

		// Physical interface with only 2 transitions should be IGNORED
		{DeviceID: 6, DeviceName: "RO-X86", SubjectType: "interface", SubjectKey: "ether6", SubjectName: "ether6", Status: "offline", CreatedAt: base.Add(40 * time.Minute)},
		{DeviceID: 6, DeviceName: "RO-X86", SubjectType: "interface", SubjectKey: "ether6", SubjectName: "ether6", Status: "online", CreatedAt: base.Add(42 * time.Minute)},

		// Single event should NOT be flagged
		{DeviceID: 16, DeviceName: "OLT-1", SubjectType: "onu", SubjectKey: "onu-99", SubjectName: "epon 0/1/1 onu 99", Status: "offline", CreatedAt: base.Add(50 * time.Minute)},
	}

	onuMeta := map[subjectID]ONUMeta{
		{deviceID: 16, subjectType: "onu", subjectKey: "onu-6"}: {
			DisplayName: "Rumah Pak Budi",
			MACAddress:  "78:1d:4a:82:fa:ec",
			PONPort:     "0/1/2",
			Status:      "online",
			RxPowerDBm:  &weakRx,
			TxPowerDBm:  &tx,
		},
	}
	ifaceMeta := map[subjectID]InterfaceMeta{
		{deviceID: 6, subjectType: "interface", subjectKey: "<pppoe-196sujadi>"}: {
			Status:   "offline",
			CallerID: "E0:1C:FC:DE:E3:89",
		},
		{deviceID: 6, subjectType: "interface", subjectKey: "ether6"}: {
			Status: "online",
		},
	}

	report := Aggregate(events, onuMeta, ifaceMeta, Filter{Window: Window24h}, now)

	if report.Summary.Total != 2 {
		t.Fatalf("expected 2 anomalous items (ignoring <=2 transitions), got %+v", report.Summary)
	}
	if report.Summary.Flapping != 1 || report.Summary.Intermittent != 1 {
		t.Fatalf("unexpected severity counts: %+v", report.Summary)
	}
	if report.Summary.ONU != 1 || report.Summary.PPPoE != 1 || report.Summary.Interface != 0 {
		t.Fatalf("unexpected category counts: %+v", report.Summary)
	}
	if report.Summary.TotalTransitions != 9 {
		t.Fatalf("expected 9 total transitions, got %d", report.Summary.TotalTransitions)
	}

	// Ranked: flapping first, intermittent second.
	first := report.Items[0]
	if first.Category != CategoryONU || first.Severity != SeverityFlapping {
		t.Fatalf("expected ONU flapping first, got %+v", first)
	}
	if first.SubjectName != "Rumah Pak Budi" || first.Identifier != "78:1D:4A:82:FA:EC" {
		t.Fatalf("expected enriched ONU metadata, got %+v", first)
	}
	if !strings.Contains(first.Reason, "redaman Rx lemah") {
		t.Fatalf("expected weak Rx note in reason, got %q", first.Reason)
	}

	second := report.Items[1]
	if second.Category != CategoryPPPoE || second.Severity != SeverityIntermittent || second.Identifier != "E0:1C:FC:DE:E3:89" {
		t.Fatalf("unexpected PPPoE anomaly: %+v", second)
	}
}

func TestAggregateRespectsCategoryAndSeverityFilters(t *testing.T) {
	base := time.Date(2026, 12, 17, 4, 0, 0, 0, time.UTC)
	events := []RawEvent{
		{DeviceID: 6, DeviceName: "RO-X86", SubjectType: "interface", SubjectKey: "<pppoe-a>", SubjectName: "<pppoe-a>", Status: "offline", CreatedAt: base},
		{DeviceID: 6, DeviceName: "RO-X86", SubjectType: "interface", SubjectKey: "<pppoe-a>", SubjectName: "<pppoe-a>", Status: "online", CreatedAt: base.Add(10 * time.Minute)},
		{DeviceID: 6, DeviceName: "RO-X86", SubjectType: "interface", SubjectKey: "<pppoe-a>", SubjectName: "<pppoe-a>", Status: "offline", CreatedAt: base.Add(20 * time.Minute)},
		{DeviceID: 6, DeviceName: "RO-X86", SubjectType: "interface", SubjectKey: "ether1", SubjectName: "ether1", Status: "offline", CreatedAt: base},
		{DeviceID: 6, DeviceName: "RO-X86", SubjectType: "interface", SubjectKey: "ether1", SubjectName: "ether1", Status: "online", CreatedAt: base.Add(10 * time.Minute)},
		{DeviceID: 6, DeviceName: "RO-X86", SubjectType: "interface", SubjectKey: "ether1", SubjectName: "ether1", Status: "offline", CreatedAt: base.Add(20 * time.Minute)},
	}

	report := Aggregate(events, nil, nil, Filter{Window: Window1h, Category: CategoryPPPoE, Severity: SeverityIntermittent}, base.Add(time.Hour))
	if len(report.Items) != 1 || report.Items[0].SubjectKey != "<pppoe-a>" {
		t.Fatalf("expected only filtered PPPoE item, got %+v", report.Items)
	}
}
