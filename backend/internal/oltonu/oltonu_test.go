package oltonu

import (
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"
)

func TestParseCDataONUs(t *testing.T) {
	names := []gosnmp.SnmpPDU{
		{Name: oidCDataONUName + ".21495809", Value: []byte("epon 0/1/1 onu 1")},
		{Name: oidCDataONUName + ".21495811", Value: []byte("epon 0/1/1 onu 3")},
	}
	macs := []gosnmp.SnmpPDU{
		{Name: oidCDataONUMAC + ".21495809", Value: []byte{0xc6, 0xb7, 0xa8, 0xd9, 0xde, 0x3d}},
		{Name: oidCDataONUMAC + ".21495811", Value: []byte{0x78, 0x1d, 0x4a, 0x82, 0xfa, 0xec}},
	}
	statuses := []gosnmp.SnmpPDU{
		{Name: oidCDataONUStatus + ".21495809", Value: 2}, // offline
		{Name: oidCDataONUStatus + ".21495811", Value: 1}, // online
	}
	distances := []gosnmp.SnmpPDU{
		{Name: oidCDataONUDistance + ".21495809", Value: 0},
		{Name: oidCDataONUDistance + ".21495811", Value: 1660},
	}
	regSecs := []gosnmp.SnmpPDU{
		{Name: oidCDataONURegisterSec + ".21495809", Value: uint32(292806)},
		{Name: oidCDataONURegisterSec + ".21495811", Value: uint32(84587)},
	}
	rxPowers := []gosnmp.SnmpPDU{
		{Name: oidCDataONURxPower + ".21495811.1.1", Value: -1431},
	}
	txPowers := []gosnmp.SnmpPDU{
		{Name: oidCDataONUTxPower + ".21495811.1.1", Value: 187},
	}
	temps := []gosnmp.SnmpPDU{
		{Name: oidCDataONUTemp + ".21495811.1.1", Value: 4891},
	}

	got := parseCDataONUs(names, macs, statuses, distances, regSecs, rxPowers, txPowers, temps)
	if len(got) != 2 {
		t.Fatalf("expected 2 ONUs, got %d", len(got))
	}

	off := got[0]
	if off.ONUKey != "21495809" || off.PONPort != "0/1/1" || off.ONUNumber != 1 {
		t.Fatalf("unexpected offline ONU identity: %+v", off)
	}
	if off.Status != StatusOffline || off.MACAddress != "c6:b7:a8:d9:de:3d" {
		t.Fatalf("unexpected offline ONU status/mac: %+v", off)
	}
	if off.OLTUptimeSec != nil {
		t.Fatalf("expected offline ONU uptime to be nil, got %d", *off.OLTUptimeSec)
	}

	on := got[1]
	if on.Status != StatusOnline || on.MACAddress != "78:1d:4a:82:fa:ec" {
		t.Fatalf("unexpected online ONU: %+v", on)
	}
	if on.RxPowerDBm == nil || *on.RxPowerDBm != -14.31 {
		t.Fatalf("expected rx=-14.31, got %v", on.RxPowerDBm)
	}
	if on.TxPowerDBm == nil || *on.TxPowerDBm != 1.87 {
		t.Fatalf("expected tx=1.87, got %v", on.TxPowerDBm)
	}
	if on.OLTUptimeSec == nil || *on.OLTUptimeSec != 84587 {
		t.Fatalf("expected uptime=84587, got %v", on.OLTUptimeSec)
	}
	if on.DistanceM == nil || *on.DistanceM != 1660 {
		t.Fatalf("expected distance=1660, got %v", on.DistanceM)
	}
	if on.TemperatureC == nil || *on.TemperatureC != 48.91 {
		t.Fatalf("expected temp=48.91, got %v", on.TemperatureC)
	}
}

func TestParseHiosoONUs(t *testing.T) {
	macs := []gosnmp.SnmpPDU{
		{Name: oidHiosoONUMAC + ".1.1.1", Value: []byte("b4dedfdf240b")},
		{Name: oidHiosoONUMAC + ".1.1.2", Value: []byte("6cd2b3f2033f")},
	}
	statuses := []gosnmp.SnmpPDU{
		{Name: oidHiosoONUStatus + ".1.1.1", Value: 1},
		{Name: oidHiosoONUStatus + ".1.1.2", Value: 2},
	}
	names := []gosnmp.SnmpPDU{
		{Name: oidHiosoONUName + ".1.1.1", Value: []byte("hotspot sebelah mushollah")},
		{Name: oidHiosoONUName + ".1.1.2", Value: []byte("NA")},
	}
	distances := []gosnmp.SnmpPDU{
		{Name: oidHiosoONUDistance + ".1.1.1", Value: 810},
	}
	txPowers := []gosnmp.SnmpPDU{
		{Name: oidHiosoONUTxPower + ".1.1.1", Value: []byte("1.86")},
	}
	rxPowers := []gosnmp.SnmpPDU{
		{Name: oidHiosoONURxPower + ".1.1.1", Value: []byte("-23.57")},
	}
	temps := []gosnmp.SnmpPDU{
		{Name: oidHiosoONUTemp + ".1.1.1", Value: []byte("45.32")},
	}

	got := parseHiosoONUs(macs, statuses, names, distances, txPowers, rxPowers, temps)
	if len(got) != 2 {
		t.Fatalf("expected 2 ONUs, got %d", len(got))
	}

	first := got[0]
	if first.PONPort != "1/1" || first.ONUNumber != 1 || first.MACAddress != "b4:de:df:df:24:0b" {
		t.Fatalf("unexpected HIOSO ONU: %+v", first)
	}
	if first.OLTName != "hotspot sebelah mushollah" || first.Status != StatusOnline {
		t.Fatalf("unexpected HIOSO name/status: %+v", first)
	}
	if first.TxPowerDBm == nil || *first.TxPowerDBm != 1.86 {
		t.Fatalf("expected tx=1.86, got %v", first.TxPowerDBm)
	}
	if first.RxPowerDBm == nil || *first.RxPowerDBm != -23.57 {
		t.Fatalf("expected rx=-23.57, got %v", first.RxPowerDBm)
	}

	second := got[1]
	if second.OLTName != "" || second.Status != StatusOffline {
		t.Fatalf("expected NA to normalize to empty name and offline status, got %+v", second)
	}
}

func TestTransitionStateTracksUptimeAndDowntime(t *testing.T) {
	t0 := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(15 * time.Minute)
	t2 := t1.Add(45 * time.Minute)

	// Initial online discovery
	s := transitionState(existingONUState{}, false, StatusOnline, t0)
	if s.statusChangedAt == nil || !s.statusChangedAt.Equal(t0) || s.lastOnlineAt == nil {
		t.Fatalf("unexpected initial online state: %+v", s)
	}

	// Transition online -> offline
	s = transitionState(s, true, StatusOffline, t1)
	if s.statusChangedAt == nil || !s.statusChangedAt.Equal(t1) || s.lastOfflineAt == nil || !s.lastOfflineAt.Equal(t1) {
		t.Fatalf("unexpected offline transition: %+v", s)
	}

	// Remain offline: statusChangedAt must stay t1 so downtime keeps counting
	s = transitionState(s, true, StatusOffline, t1.Add(10*time.Minute))
	if !s.statusChangedAt.Equal(t1) {
		t.Fatalf("expected statusChangedAt to stay %v while offline, got %v", t1, s.statusChangedAt)
	}

	// Recover offline -> online: records lastDowntimeSec = 45m (2700s)
	s = transitionState(s, true, StatusOnline, t2)
	if s.lastDowntimeSec == nil || *s.lastDowntimeSec != 2700 {
		t.Fatalf("expected lastDowntimeSec=2700, got %v", s.lastDowntimeSec)
	}
	if !s.statusChangedAt.Equal(t2) || !s.lastOnlineAt.Equal(t2) {
		t.Fatalf("unexpected recovery timestamps: %+v", s)
	}
}

func TestResolveArchiveStateAndSummary(t *testing.T) {
	archivedAt := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	prev := existingONUState{
		macAddress:    "c6:b7:a8:d9:de:3d",
		status:        StatusOffline,
		archivedAt:    &archivedAt,
		archiveReason: "auto",
	}

	// Still offline with same MAC -> keep archived across SNMP polls.
	at, reason := resolveArchiveState(prev, true, StatusOffline, "C6:B7:A8:D9:DE:3D")
	if at == nil || !at.Equal(archivedAt) || reason != "auto" {
		t.Fatalf("expected archived state preserved, got at=%v reason=%q", at, reason)
	}

	// Comes back online -> automatically unarchive.
	at, reason = resolveArchiveState(prev, true, StatusOnline, "c6:b7:a8:d9:de:3d")
	if at != nil || reason != "" {
		t.Fatalf("expected auto-unarchive when ONU becomes online, got at=%v reason=%q", at, reason)
	}

	// Replaced with a different MAC on the same slot -> automatically unarchive.
	at, reason = resolveArchiveState(prev, true, StatusOffline, "aa:bb:cc:dd:ee:ff")
	if at != nil || reason != "" {
		t.Fatalf("expected auto-unarchive when MAC changes, got at=%v reason=%q", at, reason)
	}

	// Summary separates archived ONUs from active totals.
	weakRx := -28.5
	goodRx := -18.0
	items := []ONU{
		{Status: StatusOnline, RxPowerDBm: &goodRx},
		{Status: StatusOnline, RxPowerDBm: &weakRx},
		{Status: StatusOffline},
		{Status: StatusOffline, ArchivedAt: &archivedAt},
		{Status: StatusOffline, ArchivedAt: &archivedAt},
	}
	sum := computeSummary(items, func(o ONU) (Status, *float64, bool) {
		return o.Status, o.RxPowerDBm, o.ArchivedAt != nil
	})
	if sum.Total != 3 || sum.Online != 2 || sum.Offline != 1 || sum.WeakSignal != 1 || sum.Archived != 2 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
}
