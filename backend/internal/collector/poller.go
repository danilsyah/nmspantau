package collector

import (
	"context"
	"time"

	"nmsjaringanku/backend/internal/device"
	"nmsjaringanku/backend/internal/subscribers"
)

// Operational states reported by SNMP ifOperStatus and RouterOS interfaces.
const (
	InterfaceUp      = "up"
	InterfaceDown    = "down"
	InterfaceUnknown = "unknown"
)

// InterfaceSample holds one interface's cumulative counters and operational
// state from a poll.
type InterfaceSample struct {
	Name      string
	InOctets  *uint64
	OutOctets *uint64
	Status    string
	CallerID  string
}

// SubscriberSample holds one active PPPoE or Hotspot session from a router poll.
type SubscriberSample struct {
	ServiceType   subscribers.ServiceType
	SessionKey    string
	Username      string
	IPAddress     string
	CallerID      string
	UptimeSeconds uint64
	InOctets      *uint64
	OutOctets     *uint64
}

// Sample represents the raw telemetry collected from a single device poll.
type Sample struct {
	RecordedAt        time.Time
	Reachable         bool
	LatencyMS         *int64
	UptimeSeconds     *uint64
	CPUUsage          *float64
	MemUsage          *float64
	IfInOctets        *uint64
	IfOutOctets       *uint64
	Interfaces        []InterfaceSample
	Subscribers       []SubscriberSample
	SubscribersPolled bool
	PacketLoss        *float64
	Message           string
}

// Poller collects one telemetry sample for a configured device.
type Poller interface {
	Poll(ctx context.Context, dev device.Device) Sample
}

// DevicePoller dispatches polling to the protocol implementation matching the
// device's configured connection type.
type DevicePoller struct {
	snmp     *SNMPPoller
	mikrotik *MikrotikPoller
}

func NewDevicePoller(timeout time.Duration) *DevicePoller {
	return &DevicePoller{
		snmp:     NewSNMPPoller(timeout),
		mikrotik: NewMikrotikPoller(timeout),
	}
}

func (p *DevicePoller) Poll(ctx context.Context, dev device.Device) Sample {
	switch dev.ConnectionType {
	case device.ConnectionAPI, device.ConnectionHTTP:
		return p.mikrotik.Poll(ctx, dev)
	default:
		return p.snmp.Poll(ctx, dev)
	}
}

func floatPtr(v float64) *float64 {
	return &v
}

func int64Ptr(v int64) *int64 {
	return &v
}

func uint64Ptr(v uint64) *uint64 {
	return &v
}

func roundTwoDecimals(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
