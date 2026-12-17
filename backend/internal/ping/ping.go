// Package ping measures Internet quality from MikroTik routers by running the
// RouterOS /ping command against well-known public targets.
package ping

import (
	"math"
	"time"
)

const (
	StatusOK       = "ok"
	StatusDegraded = "degraded"
	StatusDown     = "down"
	StatusUnknown  = "unknown"

	// DegradedPacketLoss and DegradedLatencyMS are the boundaries between a
	// healthy and a degraded target. All routers failing a target means down.
	DegradedPacketLoss = 5.0
	DegradedLatencyMS  = 200.0

	DefaultCount     = 5
	DefaultInterval  = 2 * time.Minute
	DefaultTimeout   = 10 * time.Second
	DefaultRetention = 7 * 24 * time.Hour
)

// Target is a public host whose reachability is measured from the router.
type Target struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Host string `json:"host"`
}

// DefaultTargets covers the services an RT/RWNet operator usually hears
// complaints about: DNS resolution, video, social media, and chat.
func DefaultTargets() []Target {
	return []Target{
		{Key: "dns_google", Name: "Google DNS", Host: "8.8.8.8"},
		{Key: "dns_cloudflare", Name: "Cloudflare DNS", Host: "1.1.1.1"},
		{Key: "youtube", Name: "YouTube", Host: "youtube.com"},
		{Key: "tiktok", Name: "TikTok", Host: "tiktok.com"},
		{Key: "whatsapp", Name: "WhatsApp", Host: "api.whatsapp.com"},
		{Key: "facebook", Name: "Facebook", Host: "facebook.com"},
	}
}

// Check is one stored result: one target measured from one device.
type Check struct {
	ID           int64     `json:"id"`
	DeviceID     int64     `json:"deviceId"`
	DeviceName   string    `json:"deviceName"`
	TargetKey    string    `json:"targetKey"`
	TargetName   string    `json:"targetName"`
	TargetHost   string    `json:"targetHost"`
	RecordedAt   time.Time `json:"recordedAt"`
	Sent         int       `json:"sent"`
	Received     int       `json:"received"`
	Reachable    bool      `json:"reachable"`
	PacketLoss   float64   `json:"packetLoss"`
	AvgLatencyMS *float64  `json:"avgLatencyMs"`
	MaxLatencyMS *float64  `json:"maxLatencyMs"`
	Message      string    `json:"message,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

// RecordInput contains the fields persisted for one RouterOS ping run.
type RecordInput struct {
	DeviceID     int64
	Target       Target
	RecordedAt   time.Time
	Sent         int
	Received     int
	AvgLatencyMS *float64
	MaxLatencyMS *float64
	Message      string
}

// ProbeResult is the parsed output of one RouterOS ping invocation.
type ProbeResult struct {
	Sent         int
	Received     int
	AvgLatencyMS *float64
	MaxLatencyMS *float64
	Message      string
}

func (r ProbeResult) Reachable() bool {
	return r.Received > 0
}

// PacketLoss returns the percentage of unanswered probes, clamped to 0–100.
func (r ProbeResult) PacketLoss() float64 {
	if r.Sent <= 0 {
		return 100
	}
	loss := float64(r.Sent-r.Received) / float64(r.Sent) * 100
	if math.IsNaN(loss) {
		return 100
	}
	if loss < 0 {
		return 0
	}
	if loss > 100 {
		return 100
	}
	return math.Round(loss*100) / 100
}

// HistoryFilter bounds historical ping queries for one device.
type HistoryFilter struct {
	From  *time.Time
	To    *time.Time
	Limit int
}

const (
	DefaultHistoryLimit = 120
	MaxHistoryLimit     = 1000
)

// TargetHealth aggregates the latest checks for one target across routers.
type TargetHealth struct {
	TargetKey        string     `json:"targetKey"`
	TargetName       string     `json:"targetName"`
	TargetHost       string     `json:"targetHost"`
	Status           string     `json:"status"`
	DevicesChecked   int        `json:"devicesChecked"`
	DevicesReachable int        `json:"devicesReachable"`
	PacketLoss       float64    `json:"packetLoss"`
	AvgLatencyMS     *float64   `json:"avgLatencyMs"`
	CheckedAt        *time.Time `json:"checkedAt"`
}

// DeviceTargetHealth is one target's health as measured from a single router.
type DeviceTargetHealth struct {
	TargetHealth
	DeviceID   int64  `json:"deviceId"`
	DeviceName string `json:"deviceName"`
}

// BuildHealth turns the latest per-device checks into a target-centric view.
// It keeps the given target order so the dashboard layout stays stable.
func BuildHealth(targets []Target, checks []Check) []TargetHealth {
	type accumulator struct {
		count        int
		reachable    int
		lossSum      float64
		latencySum   float64
		latencyCount int
		checkedAt    time.Time
	}

	byKey := make(map[string]*accumulator, len(targets))
	for _, target := range targets {
		byKey[target.Key] = &accumulator{}
	}

	for _, check := range checks {
		acc, ok := byKey[check.TargetKey]
		if !ok {
			continue
		}
		acc.count++
		if check.Reachable {
			acc.reachable++
		}
		acc.lossSum += check.PacketLoss
		if check.AvgLatencyMS != nil {
			acc.latencySum += *check.AvgLatencyMS
			acc.latencyCount++
		}
		if check.RecordedAt.After(acc.checkedAt) {
			acc.checkedAt = check.RecordedAt
		}
	}

	result := make([]TargetHealth, 0, len(targets))
	for _, target := range targets {
		acc := byKey[target.Key]
		health := TargetHealth{
			TargetKey:  target.Key,
			TargetName: target.Name,
			TargetHost: target.Host,
			Status:     StatusUnknown,
			PacketLoss: 100,
		}
		if acc.count > 0 {
			health.DevicesChecked = acc.count
			health.DevicesReachable = acc.reachable
			health.PacketLoss = math.Round(acc.lossSum/float64(acc.count)*100) / 100
			checkedAt := acc.checkedAt
			health.CheckedAt = &checkedAt
			if acc.latencyCount > 0 {
				avg := math.Round(acc.latencySum/float64(acc.latencyCount)*100) / 100
				health.AvgLatencyMS = &avg
			}

			switch {
			case acc.reachable == 0:
				health.Status = StatusDown
			case health.PacketLoss >= DegradedPacketLoss ||
				(health.AvgLatencyMS != nil && *health.AvgLatencyMS >= DegradedLatencyMS) ||
				acc.reachable < acc.count:
				health.Status = StatusDegraded
			default:
				health.Status = StatusOK
			}
		}
		result = append(result, health)
	}
	return result
}

// BuildDeviceHealth keeps each router's latest checks separate so the dashboard
// can show connection quality per device instead of a blended average. The
// input order (device name, then target key) is preserved.
func BuildDeviceHealth(targets []Target, checks []Check) []DeviceTargetHealth {
	byDevice := make(map[int64][]Check)
	names := make(map[int64]string)
	deviceIDs := make([]int64, 0)
	for _, check := range checks {
		if _, ok := byDevice[check.DeviceID]; !ok {
			deviceIDs = append(deviceIDs, check.DeviceID)
		}
		byDevice[check.DeviceID] = append(byDevice[check.DeviceID], check)
		names[check.DeviceID] = check.DeviceName
	}

	result := make([]DeviceTargetHealth, 0, len(deviceIDs)*len(targets))
	for _, deviceID := range deviceIDs {
		for _, health := range BuildHealth(targets, byDevice[deviceID]) {
			result = append(result, DeviceTargetHealth{
				TargetHealth: health,
				DeviceID:     deviceID,
				DeviceName:   names[deviceID],
			})
		}
	}
	return result
}
