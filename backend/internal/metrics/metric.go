package metrics

import (
	"time"
)

const (
	DefaultHistoryRange = time.Hour
	DefaultHistoryLimit = 120
	MaxHistoryLimit     = 1000
)

// Metric represents a single collected telemetry sample for a monitored device.
type Metric struct {
	ID          int64     `json:"id"`
	DeviceID    int64     `json:"deviceId"`
	RecordedAt  time.Time `json:"recordedAt"`
	Reachable   bool      `json:"reachable"`
	LatencyMS   *int64    `json:"latencyMs"`
	CPUUsage    *float64  `json:"cpuUsage"`
	MemUsage    *float64  `json:"memUsage"`
	IfInOctets  *uint64   `json:"ifInOctets"`
	IfOutOctets *uint64   `json:"ifOutOctets"`
	RxBps       *uint64   `json:"rxBps"`
	TxBps       *uint64   `json:"txBps"`
	PacketLoss  *float64  `json:"packetLoss"`
	CreatedAt   time.Time `json:"createdAt"`
}

// RecordInput contains the fields persisted for a collector sample.
type RecordInput struct {
	DeviceID    int64
	RecordedAt  time.Time
	Reachable   bool
	LatencyMS   *int64
	CPUUsage    *float64
	MemUsage    *float64
	IfInOctets  *uint64
	IfOutOctets *uint64
	RxBps       *uint64
	TxBps       *uint64
	PacketLoss  *float64
}

// TrafficPoint is the summed throughput across all devices at one timestamp.
type TrafficPoint struct {
	RecordedAt time.Time `json:"recordedAt"`
	RxBps      uint64    `json:"rxBps"`
	TxBps      uint64    `json:"txBps"`
}

// HistoryFilter bounds historical metric queries for a device.
type HistoryFilter struct {
	From  *time.Time
	To    *time.Time
	Limit int
}

// ComputeThroughputBps derives bits-per-second from two cumulative octet
// counters and their sample timestamps. It returns nil if either counter is
// missing, elapsed time is non-positive, or the counter wrapped/reset.
func ComputeThroughputBps(prevOctets, currOctets *uint64, prevTime, currTime time.Time) *uint64 {
	if prevOctets == nil || currOctets == nil {
		return nil
	}
	elapsed := currTime.Sub(prevTime).Seconds()
	if elapsed <= 0 {
		return nil
	}
	if *currOctets < *prevOctets {
		return nil
	}
	deltaBits := float64(*currOctets-*prevOctets) * 8.0
	bps := uint64(deltaBits / elapsed)
	return &bps
}
