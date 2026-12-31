package collector

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"

	"nmsjaringanku/backend/internal/device"
	"nmsjaringanku/backend/internal/metrics"
	"nmsjaringanku/backend/internal/subscribers"
)

func TestParseCPUUsage(t *testing.T) {
	pdus := []gosnmp.SnmpPDU{
		{Name: oidHRProcessorLoad + ".1", Value: 20},
		{Name: oidHRProcessorLoad + ".2", Value: uint32(40)},
		{Name: oidHRProcessorLoad + ".3", Value: 255}, // invalid > 100 ignored
	}

	got := parseCPUUsage(pdus)
	if got == nil {
		t.Fatal("expected cpu usage, got nil")
	}
	if *got != 30 {
		t.Fatalf("expected 30%%, got %.2f", *got)
	}
}

func TestParseMemoryUsage(t *testing.T) {
	types := []gosnmp.SnmpPDU{
		{Name: oidHRStorageType + ".1", Value: "." + oidHRStorageRAM},
		{Name: oidHRStorageType + ".2", Value: "1.3.6.1.2.1.25.2.1.4"}, // disk, not RAM
	}
	units := []gosnmp.SnmpPDU{
		{Name: oidHRStorageAllocUnit + ".1", Value: uint32(1024)},
		{Name: oidHRStorageAllocUnit + ".2", Value: uint32(4096)},
	}
	sizes := []gosnmp.SnmpPDU{
		{Name: oidHRStorageSize + ".1", Value: uint32(1000)},
		{Name: oidHRStorageSize + ".2", Value: uint32(10000)},
	}
	used := []gosnmp.SnmpPDU{
		{Name: oidHRStorageUsed + ".1", Value: uint32(250)},
		{Name: oidHRStorageUsed + ".2", Value: uint32(9000)},
	}

	got := parseMemoryUsage(types, units, sizes, used)
	if got == nil {
		t.Fatal("expected memory usage, got nil")
	}
	if *got != 25 {
		t.Fatalf("expected 25%%, got %.2f", *got)
	}
}

func TestSumInterfaceOctetsSkipsLoopback(t *testing.T) {
	ifTypes := []gosnmp.SnmpPDU{
		{Name: oidIFType + ".1", Value: 24}, // loopback
		{Name: oidIFType + ".2", Value: 6},  // ethernetCsmacd
		{Name: oidIFType + ".3", Value: 6},
	}
	inPDUs := []gosnmp.SnmpPDU{
		{Name: oidIFHCInOctets + ".1", Value: uint64(9999)},
		{Name: oidIFHCInOctets + ".2", Value: uint64(1000)},
		{Name: oidIFHCInOctets + ".3", Value: uint64(2500)},
	}
	outPDUs := []gosnmp.SnmpPDU{
		{Name: oidIFHCOutOctets + ".1", Value: uint64(8888)},
		{Name: oidIFHCOutOctets + ".2", Value: uint64(500)},
		{Name: oidIFHCOutOctets + ".3", Value: uint64(1500)},
	}

	inSum, outSum := sumInterfaceOctets(ifTypes, inPDUs, outPDUs)
	if inSum == nil || *inSum != 3500 {
		t.Fatalf("expected inSum=3500, got %v", inSum)
	}
	if outSum == nil || *outSum != 2000 {
		t.Fatalf("expected outSum=2000, got %v", outSum)
	}
}

func TestCollectMikrotikInterfacesIncludesVirtual(t *testing.T) {
	rows := []map[string]string{
		{"name": "lo", "type": "loopback", "rx-byte": "999", "tx-byte": "999"},
		{"name": "ether1", "type": "ether", "rx-byte": "100", "tx-byte": "50"},
		{"name": "bridge-lan", "type": "bridge", "rx-byte": "300", "tx-byte": "200"},
		{"name": "vlan10", "type": "vlan", "rx-byte": "40", "tx-byte": "20"},
		{"name": "wg1", "type": "wireguard", "rx-byte": "5", "tx-byte": "7"},
	}

	got := collectMikrotikInterfaces(rows)
	if len(got) != 4 {
		t.Fatalf("expected ether, bridge, vlan, and wireguard, got %d: %+v", len(got), got)
	}
	names := make([]string, 0, len(got))
	for _, item := range got {
		names = append(names, item.Name)
	}
	for _, expected := range []string{"ether1", "bridge-lan", "vlan10", "wg1"} {
		if !slices.Contains(names, expected) {
			t.Fatalf("expected interface %q in %v", expected, names)
		}
	}
}

func TestApplyMikrotikPPPCallerIDs(t *testing.T) {
	samples := []InterfaceSample{
		{Name: "ether1"},
		{Name: "<pppoe-11wasti>"},
		{Name: "<pppoe-10sinarrahayu>"},
		{Name: "pppoe-02angga"},
	}
	activeRows := []map[string]string{
		{"name": "11wasti", "caller-id": "78:1D:4A:82:FA:EC"},
	}
	secretRows := []map[string]string{
		{"name": "11wasti", "last-caller-id": "AA:BB:CC:DD:EE:00"},
		{"name": "10sinarrahayu", "last-caller-id": "C4:AD:34:12:34:56"},
		{"name": "02angga", "caller-id": "E8:B5:41:34:8E:AB"},
	}

	applyMikrotikPPPCallerIDs(samples, activeRows, secretRows)

	if samples[0].CallerID != "" {
		t.Fatalf("expected non-PPPoE interface to have empty caller ID, got %q", samples[0].CallerID)
	}
	if samples[1].CallerID != "78:1D:4A:82:FA:EC" {
		t.Fatalf("expected active caller ID to win, got %q", samples[1].CallerID)
	}
	if samples[2].CallerID != "C4:AD:34:12:34:56" {
		t.Fatalf("expected secret last-caller-id fallback, got %q", samples[2].CallerID)
	}
	if samples[3].CallerID != "E8:B5:41:34:8E:AB" {
		t.Fatalf("expected secret caller-id fallback, got %q", samples[3].CallerID)
	}
}

func TestSumMikrotikInterfaceBytesPrefersPhysical(t *testing.T) {
	rows := []map[string]string{
		{"name": "lo", "type": "loopback", "rx-byte": "999", "tx-byte": "999"},
		{"name": "bridge1", "type": "bridge", "rx-byte": "5000", "tx-byte": "5000"},
		{"name": "ether1", "type": "ether", "rx-byte": "1200", "tx-byte": "800"},
		{"name": "sfp1", "type": "sfp-sfpplus", "rx-byte": "300", "tx-byte": "200"},
	}

	inSum, outSum := sumMikrotikInterfaceBytes(rows)
	if inSum == nil || *inSum != 1500 {
		t.Fatalf("expected physical rx=1500, got %v", inSum)
	}
	if outSum == nil || *outSum != 1000 {
		t.Fatalf("expected physical tx=1000, got %v", outSum)
	}
}

type fakeDeviceStore struct {
	mu      sync.Mutex
	devices []device.Device
	seen    []int64
	offline []int64
}

func (f *fakeDeviceStore) List(context.Context, device.Filter) ([]device.Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]device.Device, len(f.devices))
	copy(out, f.devices)
	return out, nil
}
func (f *fakeDeviceStore) Get(context.Context, int64) (device.Device, error) {
	return device.Device{}, device.ErrNotFound
}
func (f *fakeDeviceStore) Create(context.Context, device.Input) (device.Device, error) {
	return device.Device{}, nil
}
func (f *fakeDeviceStore) Update(context.Context, int64, device.Input) (device.Device, error) {
	return device.Device{}, nil
}
func (f *fakeDeviceStore) Delete(context.Context, int64) error { return nil }
func (f *fakeDeviceStore) MarkSeen(_ context.Context, id int64, _ time.Time) error {
	f.mu.Lock()
	f.seen = append(f.seen, id)
	f.mu.Unlock()
	return nil
}
func (f *fakeDeviceStore) MarkOffline(_ context.Context, id int64) error {
	f.mu.Lock()
	f.offline = append(f.offline, id)
	f.mu.Unlock()
	return nil
}

type fakeMetricStore struct {
	mu      sync.Mutex
	records []metrics.RecordInput
	latest  map[int64]*metrics.Metric
	pruned  []time.Time
}

func (f *fakeMetricStore) Record(_ context.Context, input metrics.RecordInput) (metrics.Metric, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.records = append(f.records, input)
	m := metrics.Metric{
		ID:          int64(len(f.records)),
		DeviceID:    input.DeviceID,
		RecordedAt:  input.RecordedAt,
		Reachable:   input.Reachable,
		LatencyMS:   input.LatencyMS,
		CPUUsage:    input.CPUUsage,
		MemUsage:    input.MemUsage,
		IfInOctets:  input.IfInOctets,
		IfOutOctets: input.IfOutOctets,
		RxBps:       input.RxBps,
		TxBps:       input.TxBps,
		PacketLoss:  input.PacketLoss,
	}
	if f.latest == nil {
		f.latest = make(map[int64]*metrics.Metric)
	}
	f.latest[input.DeviceID] = &m
	return m, nil
}
func (f *fakeMetricStore) LatestByDevice(_ context.Context, id int64) (*metrics.Metric, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.latest[id], nil
}
func (f *fakeMetricStore) LatestAll(context.Context) ([]metrics.Metric, error) { return nil, nil }
func (f *fakeMetricStore) History(context.Context, int64, metrics.HistoryFilter) ([]metrics.Metric, error) {
	return nil, nil
}
func (f *fakeMetricStore) Traffic(context.Context, metrics.HistoryFilter) ([]metrics.TrafficPoint, error) {
	return nil, nil
}
func (f *fakeMetricStore) PruneBefore(_ context.Context, cutoff time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pruned = append(f.pruned, cutoff)
	return 0, nil
}

type fakeInterfaceStore struct {
	mu      sync.Mutex
	batches [][]metrics.InterfaceRecordInput
	pruned  []time.Time
}

func (f *fakeInterfaceStore) RecordBatch(_ context.Context, inputs []metrics.InterfaceRecordInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.batches = append(f.batches, inputs)
	return nil
}
func (f *fakeInterfaceStore) List(context.Context, int64) ([]metrics.InterfaceInfo, error) {
	return nil, nil
}
func (f *fakeInterfaceStore) Traffic(context.Context, int64, string, metrics.HistoryFilter) ([]metrics.TrafficPoint, error) {
	return nil, nil
}
func (f *fakeInterfaceStore) LatestStatuses(context.Context) ([]metrics.InterfaceState, error) {
	return nil, nil
}
func (f *fakeInterfaceStore) PruneBefore(_ context.Context, cutoff time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pruned = append(f.pruned, cutoff)
	return 0, nil
}

type fakePoller struct {
	fn func(device.Device) Sample
}

func (p *fakePoller) Poll(_ context.Context, dev device.Device) Sample {
	return p.fn(dev)
}

func TestWorkerComputesThroughputAndUpdatesStatus(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(10 * time.Second)

	devStore := &fakeDeviceStore{
		devices: []device.Device{
			{ID: 1, Name: "OLT-1"},
			{ID: 2, Name: "RB-2"},
		},
	}
	metricStore := &fakeMetricStore{}
	interfaceStore := &fakeInterfaceStore{}

	callCount := 0
	poller := &fakePoller{
		fn: func(dev device.Device) Sample {
			if dev.ID == 2 {
				return Sample{
					RecordedAt: t1,
					Reachable:  false,
					PacketLoss: floatPtr(100),
					Message:    "timeout",
				}
			}
			callCount++
			if callCount == 1 {
				return Sample{
					RecordedAt:  t0,
					Reachable:   true,
					LatencyMS:   int64Ptr(5),
					CPUUsage:    floatPtr(22),
					IfInOctets:  uint64Ptr(1_000_000),
					IfOutOctets: uint64Ptr(500_000),
					Interfaces: []InterfaceSample{
						{Name: "ether1", InOctets: uint64Ptr(1_000_000), OutOctets: uint64Ptr(500_000)},
					},
					PacketLoss: floatPtr(0),
				}
			}
			return Sample{
				RecordedAt:  t1,
				Reachable:   true,
				LatencyMS:   int64Ptr(6),
				CPUUsage:    floatPtr(24),
				IfInOctets:  uint64Ptr(1_125_000), // +125,000 B / 10s = 100,000 bps
				IfOutOctets: uint64Ptr(562_500),   // +62,500 B / 10s = 50,000 bps
				Interfaces: []InterfaceSample{
					{Name: "ether1", InOctets: uint64Ptr(1_125_000), OutOctets: uint64Ptr(562_500)},
				},
				PacketLoss: floatPtr(0),
			}
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	worker := NewWorker(devStore, metricStore, poller, logger, WorkerOptions{
		Interval:         30 * time.Second,
		Timeout:          2 * time.Second,
		Concurrency:      2,
		OfflineThreshold: 1,
		Interfaces:       interfaceStore,
	})

	worker.RunOnce(context.Background())
	worker.RunOnce(context.Background())

	if len(metricStore.records) != 4 {
		t.Fatalf("expected 4 recorded metrics, got %d", len(metricStore.records))
	}

	latestDev1 := metricStore.latest[1]
	if latestDev1 == nil || latestDev1.RxBps == nil || *latestDev1.RxBps != 100_000 {
		t.Fatalf("expected device 1 rxBps=100000, got %+v", latestDev1)
	}
	if latestDev1.TxBps == nil || *latestDev1.TxBps != 50_000 {
		t.Fatalf("expected device 1 txBps=50000, got %+v", latestDev1)
	}
	if len(devStore.seen) != 2 {
		t.Fatalf("expected device 1 marked seen twice, got %v", devStore.seen)
	}
	if len(devStore.offline) != 2 {
		t.Fatalf("expected device 2 marked offline twice, got %v", devStore.offline)
	}

	if len(interfaceStore.batches) != 2 {
		t.Fatalf("expected 2 interface batches, got %d", len(interfaceStore.batches))
	}
	latestInterface := interfaceStore.batches[1][0]
	if latestInterface.Name != "ether1" || latestInterface.RxBps == nil || *latestInterface.RxBps != 100_000 {
		t.Fatalf("unexpected interface sample: %+v", latestInterface)
	}
}

func TestWorkerRequiresConsecutiveFailuresBeforeMarkingOffline(t *testing.T) {
	devStore := &fakeDeviceStore{
		devices: []device.Device{{ID: 17, Name: "OLT-E-CDATA-02"}},
	}
	metricStore := &fakeMetricStore{}
	reachable := false
	poller := &fakePoller{
		fn: func(device.Device) Sample {
			return Sample{RecordedAt: time.Now().UTC(), Reachable: reachable}
		},
	}
	worker := NewWorker(devStore, metricStore, poller, slog.New(slog.NewTextHandler(io.Discard, nil)), WorkerOptions{})
	ctx := context.Background()

	// 1st and 2nd transient SNMP timeouts must NOT mark device offline.
	worker.RunOnce(ctx)
	worker.RunOnce(ctx)
	if len(devStore.offline) != 0 {
		t.Fatalf("expected 0 offline marks after 2 transient fails, got %d", len(devStore.offline))
	}

	// Recovery resets the consecutive failure counter.
	reachable = true
	worker.RunOnce(ctx)
	if len(devStore.seen) != 1 {
		t.Fatalf("expected 1 seen mark, got %d", len(devStore.seen))
	}

	// 3 consecutive failures confirm real device outage and mark offline.
	reachable = false
	worker.RunOnce(ctx)
	worker.RunOnce(ctx)
	if len(devStore.offline) != 0 {
		t.Fatalf("expected still 0 offline marks after 2 consecutive fails post-reset, got %d", len(devStore.offline))
	}
	worker.RunOnce(ctx)
	if len(devStore.offline) != 1 {
		t.Fatalf("expected device marked offline on 3rd consecutive failure, got %d", len(devStore.offline))
	}
}

func TestWorkerPrunesInterfacesWithSeparateRetention(t *testing.T) {
	devStore := &fakeDeviceStore{}
	metricStore := &fakeMetricStore{}
	interfaceStore := &fakeInterfaceStore{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	worker := NewWorker(devStore, metricStore, &fakePoller{}, logger, WorkerOptions{
		Retention:          7 * 24 * time.Hour,
		InterfaceRetention: 48 * time.Hour,
		Interfaces:         interfaceStore,
	})

	worker.RunOnce(context.Background())

	if len(metricStore.pruned) != 1 {
		t.Fatalf("expected 1 metric prune call, got %d", len(metricStore.pruned))
	}
	if len(interfaceStore.pruned) != 1 {
		t.Fatalf("expected 1 interface prune call, got %d", len(interfaceStore.pruned))
	}
	delta := interfaceStore.pruned[0].Sub(metricStore.pruned[0])
	if delta < 4*24*time.Hour || delta > 6*24*time.Hour {
		t.Fatalf("expected interface cutoff ~5 days newer than metric cutoff, got delta %v", delta)
	}
}

type fakeSubscriberStore struct {
	mu      sync.Mutex
	synced  map[int64][]subscribers.SessionInput
	pruned  int
}

func (f *fakeSubscriberStore) SyncDevice(_ context.Context, deviceID int64, _ time.Time, sessions []subscribers.SessionInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.synced == nil {
		f.synced = make(map[int64][]subscribers.SessionInput)
	}
	f.synced[deviceID] = sessions
	return nil
}
func (f *fakeSubscriberStore) PruneStaleSessions(context.Context, time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pruned++
	return 0, nil
}
func (f *fakeSubscriberStore) PruneCountsBefore(context.Context, time.Time) (int64, error) {
	return 0, nil
}
func (f *fakeSubscriberStore) Snapshot(context.Context, subscribers.Filter) (subscribers.Snapshot, error) {
	return subscribers.Snapshot{}, nil
}
func (f *fakeSubscriberStore) Summary(context.Context) (subscribers.Summary, error) {
	return subscribers.Summary{}, nil
}
func (f *fakeSubscriberStore) EvaluateDropCandidates(context.Context, time.Duration, time.Duration) ([]subscribers.DropCandidate, error) {
	return nil, nil
}

func TestParseMikrotikActiveSubscribers(t *testing.T) {
	ppp := parseMikrotikPPPActive([]map[string]string{
		{"name": "user1", "address": "10.10.0.2", "caller-id": "AA:BB:CC:DD:EE:01", "uptime": "1d2h3m4s", "service": "pppoe"},
		{"name": "vpn-admin", "address": "10.99.0.2", "uptime": "5h", "service": "l2tp"},
	})
	if len(ppp) != 1 || ppp[0].Username != "user1" || ppp[0].UptimeSeconds != 86400+7200+180+4 {
		t.Fatalf("unexpected ppp parsed: %+v", ppp)
	}

	hs := parseMikrotikHotspotActive([]map[string]string{
		{"user": "voucher01", "address": "192.168.50.10", "mac-address": "11:22:33:44:55:66", "uptime": "15m30s", "bytes-in": "1000", "bytes-out": "2000"},
	})
	if len(hs) != 1 || hs[0].Username != "voucher01" || hs[0].UptimeSeconds != 930 || hs[0].InOctets == nil || *hs[0].InOctets != 1000 {
		t.Fatalf("unexpected hotspot parsed: %+v", hs)
	}
}

func TestWorkerSyncsRouterSubscribersAndComputesRates(t *testing.T) {
	t0 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(10 * time.Second)

	devStore := &fakeDeviceStore{
		devices: []device.Device{
			{ID: 6, Name: "RO-X86", DeviceType: device.TypeRouter, ConnectionType: device.ConnectionAPI},
			{ID: 15, Name: "SW-DIST", DeviceType: device.TypeSwitch, ConnectionType: device.ConnectionHTTP},
		},
	}
	metricStore := &fakeMetricStore{}
	subStore := &fakeSubscriberStore{}

	poll := 0
	poller := &fakePoller{
		fn: func(dev device.Device) Sample {
			if dev.ID != 6 {
				return Sample{RecordedAt: t0, Reachable: true, SubscribersPolled: true}
			}
			poll++
			if poll == 1 {
				return Sample{
					RecordedAt:        t0,
					Reachable:         true,
					SubscribersPolled: true,
					Interfaces: []InterfaceSample{
						{Name: "<pppoe-user1>", InOctets: uint64Ptr(1000), OutOctets: uint64Ptr(2000)},
					},
					Subscribers: []SubscriberSample{
						{ServiceType: subscribers.ServicePPPoE, SessionKey: "user1@10.0.0.2", Username: "user1", UptimeSeconds: 100},
						{ServiceType: subscribers.ServiceHotspot, SessionKey: "hs1@AA:BB", Username: "hs1", UptimeSeconds: 50, InOctets: uint64Ptr(500), OutOctets: uint64Ptr(1000)},
					},
				}
			}
			return Sample{
				RecordedAt:        t1,
				Reachable:         true,
				SubscribersPolled: true,
				Interfaces: []InterfaceSample{
					{Name: "<pppoe-user1>", InOctets: uint64Ptr(126000), OutOctets: uint64Ptr(64500)}, // +125000B/10s=100000bps, +62500B/10s=50000bps
				},
				Subscribers: []SubscriberSample{
					{ServiceType: subscribers.ServicePPPoE, SessionKey: "user1@10.0.0.2", Username: "user1", UptimeSeconds: 110},
					{ServiceType: subscribers.ServiceHotspot, SessionKey: "hs1@AA:BB", Username: "hs1", UptimeSeconds: 60, InOctets: uint64Ptr(13000), OutOctets: uint64Ptr(26000)}, // +12500B/10s=10000bps, +25000B/10s=20000bps
				},
			}
		},
	}

	worker := NewWorker(devStore, metricStore, poller, slog.New(slog.NewTextHandler(io.Discard, nil)), WorkerOptions{
		Subscribers: subStore,
	})

	worker.RunOnce(context.Background())
	worker.RunOnce(context.Background())

	if _, switchSynced := subStore.synced[15]; switchSynced {
		t.Fatalf("switch device 15 should not sync subscribers")
	}
	got := subStore.synced[6]
	if len(got) != 2 {
		t.Fatalf("expected 2 synced sessions on router 6, got %d", len(got))
	}
	if got[0].RxBps == nil || *got[0].RxBps != 100_000 || got[0].TxBps == nil || *got[0].TxBps != 50_000 {
		t.Fatalf("unexpected PPPoE rates: rx=%v tx=%v", got[0].RxBps, got[0].TxBps)
	}
	if got[1].RxBps == nil || *got[1].RxBps != 10_000 || got[1].TxBps == nil || *got[1].TxBps != 20_000 {
		t.Fatalf("unexpected Hotspot rates: rx=%v tx=%v", got[1].RxBps, got[1].TxBps)
	}
}
