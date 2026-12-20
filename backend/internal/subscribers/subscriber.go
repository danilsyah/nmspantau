// Package subscribers stores and queries active PPPoE and Hotspot subscriber
// sessions collected from MikroTik routers, along with historical count trends.
package subscribers

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ServiceType string

const (
	ServicePPPoE   ServiceType = "pppoe"
	ServiceHotspot ServiceType = "hotspot"
)

func (s ServiceType) Valid() bool {
	return s == ServicePPPoE || s == ServiceHotspot
}

type Range string

const (
	Range1h  Range = "1h"
	Range6h  Range = "6h"
	Range24h Range = "24h"
)

func (r Range) Valid() bool {
	switch r {
	case Range1h, Range6h, Range24h:
		return true
	default:
		return false
	}
}

func (r Range) Duration() time.Duration {
	switch r {
	case Range1h:
		return time.Hour
	case Range6h:
		return 6 * time.Hour
	default:
		return 24 * time.Hour
	}
}

func (r Range) BucketSeconds() int64 {
	switch r {
	case Range1h:
		return 30
	case Range6h:
		return 120
	default:
		return 300
	}
}

// StaleThreshold is how long an unreachable router's last snapshot remains
// visible (with a warning badge) before being cleared.
const StaleThreshold = 10 * time.Minute

// SessionInput is one active PPPoE or Hotspot session captured during a poll.
type SessionInput struct {
	ServiceType   ServiceType
	SessionKey    string
	Username      string
	IPAddress     string
	CallerID      string
	UptimeSeconds uint64
	StartedAt     time.Time
	RxBps         *uint64
	TxBps         *uint64
}

// Session is an active subscriber session returned by the API.
type Session struct {
	DeviceID      int64       `json:"deviceId"`
	DeviceName    string      `json:"deviceName"`
	ServiceType   ServiceType `json:"serviceType"`
	SessionKey    string      `json:"sessionKey"`
	Username      string      `json:"username"`
	IPAddress     string      `json:"ipAddress"`
	CallerID      string      `json:"callerId"`
	UptimeSeconds uint64      `json:"uptimeSeconds"`
	StartedAt     time.Time   `json:"startedAt"`
	RxBps         *uint64     `json:"rxBps"`
	TxBps         *uint64     `json:"txBps"`
	RecordedAt    time.Time   `json:"recordedAt"`
}

// RouterStatus summarizes subscriber sync status for one eligible MikroTik router.
type RouterStatus struct {
	DeviceID     int64      `json:"deviceId"`
	DeviceName   string     `json:"deviceName"`
	DeviceStatus string     `json:"deviceStatus"`
	Reachable    bool       `json:"reachable"`
	LastSyncedAt *time.Time `json:"lastSyncedAt"`
	Stale        bool       `json:"stale"`
	PPPoECount   int        `json:"pppoeCount"`
	HotspotCount int        `json:"hotspotCount"`
	TotalCount   int        `json:"totalCount"`
}

// TrendPoint is one aggregated active-subscriber sample for the trend chart.
type TrendPoint struct {
	RecordedAt   time.Time `json:"recordedAt"`
	PPPoECount   int       `json:"pppoeCount"`
	HotspotCount int       `json:"hotspotCount"`
	TotalCount   int       `json:"totalCount"`
}

// Summary holds aggregate active subscriber counts across eligible routers.
type Summary struct {
	Total              int `json:"total"`
	PPPoE              int `json:"pppoe"`
	Hotspot            int `json:"hotspot"`
	RouterCount        int `json:"routerCount"`
	UnreachableRouters int `json:"unreachableRouters"`
}

// Snapshot is the full payload for the /subscribers page.
type Snapshot struct {
	Summary     Summary        `json:"summary"`
	Routers     []RouterStatus `json:"routers"`
	Sessions    []Session      `json:"sessions"`
	Trend       []TrendPoint   `json:"trend"`
	Range       Range          `json:"range"`
	GeneratedAt time.Time      `json:"generatedAt"`
}

// Filter narrows Snapshot queries. Zero values mean "all".
type Filter struct {
	DeviceID int64
	Service  ServiceType
	Range    Range
}

// DropCandidate summarizes current vs 5-minute peak active sessions for one
// freshly synced router and service type.
type DropCandidate struct {
	DeviceID     int64
	DeviceName   string
	ServiceType  ServiceType
	CurrentCount int
	PeakCount    int
	RecordedAt   time.Time
}

type rawCountRow struct {
	DeviceID     int64
	RecordedAt   time.Time
	PPPoECount   int
	HotspotCount int
}

// aggregateTrend buckets raw per-router count samples into fixed time intervals
// and sums each router's latest sample within each bucket. Outage periods with
// no samples produce no buckets, leaving a visible gap on the chart.
func aggregateTrend(rows []rawCountRow, bucketSeconds int64) []TrendPoint {
	if len(rows) == 0 || bucketSeconds <= 0 {
		return []TrendPoint{}
	}

	type deviceSample struct {
		recordedAt time.Time
		pppoe      int
		hotspot    int
	}
	buckets := make(map[int64]map[int64]deviceSample)
	for _, row := range rows {
		bucket := (row.RecordedAt.UTC().Unix() / bucketSeconds) * bucketSeconds
		perDevice := buckets[bucket]
		if perDevice == nil {
			perDevice = make(map[int64]deviceSample)
			buckets[bucket] = perDevice
		}
		if prev, ok := perDevice[row.DeviceID]; !ok || row.RecordedAt.After(prev.recordedAt) {
			perDevice[row.DeviceID] = deviceSample{
				recordedAt: row.RecordedAt,
				pppoe:      row.PPPoECount,
				hotspot:    row.HotspotCount,
			}
		}
	}

	keys := make([]int64, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })

	points := make([]TrendPoint, 0, len(keys))
	for _, k := range keys {
		var pppoe, hotspot int
		for _, sample := range buckets[k] {
			pppoe += sample.pppoe
			hotspot += sample.hotspot
		}
		points = append(points, TrendPoint{
			RecordedAt:   time.Unix(k, 0).UTC(),
			PPPoECount:   pppoe,
			HotspotCount: hotspot,
			TotalCount:   pppoe + hotspot,
		})
	}
	return points
}

// ParseRouterOSUptime converts RouterOS uptime strings such as "2w3d4h5m6s",
// "1d02:03:04", "00:15:30", or "45s" into whole seconds.
func ParseRouterOSUptime(raw string) uint64 {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return 0
	}

	var total uint64
	// Handle optional "Nw" and "Nd" prefix followed by "HH:MM:SS"
	if strings.Contains(s, ":") {
		rest := s
		if idx := strings.IndexByte(rest, 'w'); idx > 0 {
			if n, err := strconv.ParseUint(rest[:idx], 10, 64); err == nil {
				total += n * 7 * 86400
			}
			rest = rest[idx+1:]
		}
		if idx := strings.IndexByte(rest, 'd'); idx > 0 {
			if n, err := strconv.ParseUint(rest[:idx], 10, 64); err == nil {
				total += n * 86400
			}
			rest = rest[idx+1:]
		}
		parts := strings.Split(strings.TrimSpace(rest), ":")
		if len(parts) == 3 {
			h, errH := strconv.ParseUint(parts[0], 10, 64)
			m, errM := strconv.ParseUint(parts[1], 10, 64)
			secPart := strings.SplitN(parts[2], ".", 2)[0]
			sec, errS := strconv.ParseUint(secPart, 10, 64)
			if errH == nil && errM == nil && errS == nil {
				return total + h*3600 + m*60 + sec
			}
		}
		return total
	}

	// Tokenized format: "2w3d4h5m6s" (with optional fractional seconds like "5.2s")
	var numBuf strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if (ch >= '0' && ch <= '9') || ch == '.' {
			numBuf.WriteByte(ch)
			continue
		}
		if numBuf.Len() == 0 {
			continue
		}
		valStr := strings.SplitN(numBuf.String(), ".", 2)[0]
		numBuf.Reset()
		n, err := strconv.ParseUint(valStr, 10, 64)
		if err != nil {
			continue
		}
		switch ch {
		case 'w':
			total += n * 7 * 86400
		case 'd':
			total += n * 86400
		case 'h':
			total += n * 3600
		case 'm':
			total += n * 60
		case 's':
			total += n
		}
	}
	return total
}

// ServiceLabel returns a human-readable service name for messages and UI.
func ServiceLabel(service ServiceType) string {
	switch service {
	case ServiceHotspot:
		return "Hotspot"
	default:
		return "PPPoE"
	}
}

func normalizeSessionKey(input SessionInput) string {
	key := strings.TrimSpace(input.SessionKey)
	if key != "" {
		return truncateStr(key, 190)
	}
	user := strings.TrimSpace(input.Username)
	ip := strings.TrimSpace(input.IPAddress)
	caller := strings.TrimSpace(input.CallerID)
	switch {
	case input.ServiceType == ServiceHotspot && caller != "":
		return truncateStr(fmt.Sprintf("%s@%s", user, caller), 190)
	case ip != "":
		return truncateStr(fmt.Sprintf("%s@%s", user, ip), 190)
	default:
		return truncateStr(user, 190)
	}
}

func truncateStr(value string, maxLen int) string {
	if len(value) <= maxLen {
		return value
	}
	return value[:maxLen]
}
