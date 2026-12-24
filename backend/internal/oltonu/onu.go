package oltonu

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type Status string

const (
	StatusOnline  Status = "online"
	StatusOffline Status = "offline"
	StatusUnknown Status = "unknown"
)

const WeakSignalThresholdDBm = -27.0

var ErrNotFound = errors.New("olt onu not found")

func (s Status) Valid() bool {
	switch s {
	case StatusOnline, StatusOffline, StatusUnknown:
		return true
	default:
		return false
	}
}

// ONU represents an Optical Network Unit registered on an OLT along with its
// latest optical diagnostics, status transitions, and operator alias.
type ONU struct {
	ID                  int64      `json:"id"`
	DeviceID            int64      `json:"deviceId"`
	ONUKey              string     `json:"onuKey"`
	PONPort             string     `json:"ponPort"`
	ONUNumber           uint32     `json:"onuNumber"`
	MACAddress          string     `json:"macAddress"`
	OLTName             string     `json:"oltName"`
	Alias               string     `json:"alias"`
	DisplayName         string     `json:"displayName"`
	Status              Status     `json:"status"`
	TxPowerDBm          *float64   `json:"txPowerDbm"`
	RxPowerDBm          *float64   `json:"rxPowerDbm"`
	DistanceM           *uint32    `json:"distanceM"`
	TemperatureC        *float64   `json:"temperatureC"`
	UptimeSeconds       *uint64    `json:"uptimeSeconds"`
	DowntimeSeconds     *uint64    `json:"downtimeSeconds"`
	LastDowntimeSeconds *uint64    `json:"lastDowntimeSeconds"`
	StatusChangedAt     *time.Time `json:"statusChangedAt"`
	LastOnlineAt        *time.Time `json:"lastOnlineAt"`
	LastOfflineAt       *time.Time `json:"lastOfflineAt"`
	LastPolledAt        *time.Time `json:"lastPolledAt"`
	ArchivedAt          *time.Time `json:"archivedAt"`
	ArchiveReason       string     `json:"archiveReason"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
}

// ONUWithDevice embeds OLT metadata for cross-OLT monitoring views.
type ONUWithDevice struct {
	ONU
	DeviceName string `json:"deviceName"`
	DeviceIP   string `json:"deviceIp"`
}

// Summary aggregates active ONU counts for an OLT or across all OLTs, plus
// the count of archived ONUs excluded from active monitoring and NOC reports.
type Summary struct {
	Total      int `json:"total"`
	Online     int `json:"online"`
	Offline    int `json:"offline"`
	Unknown    int `json:"unknown"`
	WeakSignal int `json:"weakSignal"`
	Archived   int `json:"archived"`
}

// Filter narrows ONU queries by device, status, PON port, archive state, or search query.
type Filter struct {
	DeviceID int64
	Status   Status
	PONPort  string
	Search   string
	Archived string // ""/"active" (default: active only), "only" (archived only), "all" (both)
}

// PolledONU holds the raw telemetry returned by an OLT SNMP walk.
type PolledONU struct {
	ONUKey       string
	PONPort      string
	ONUNumber    uint32
	MACAddress   string
	OLTName      string
	Status       Status
	TxPowerDBm   *float64
	RxPowerDBm   *float64
	DistanceM    *uint32
	TemperatureC *float64
	OLTUptimeSec *uint64
}

func resolveDisplayName(alias, oltName, ponPort string, onuNumber uint32, mac string) string {
	if trimmed := strings.TrimSpace(alias); trimmed != "" {
		return trimmed
	}
	if trimmed := strings.TrimSpace(oltName); trimmed != "" {
		return trimmed
	}
	if ponPort != "" && onuNumber > 0 {
		return fmt.Sprintf("%s · ONU #%d", ponPort, onuNumber)
	}
	if mac != "" {
		return mac
	}
	return "ONU"
}

func computeSummary[T any](items []T, extract func(T) (Status, *float64, bool)) Summary {
	var sum Summary
	for _, item := range items {
		status, rx, archived := extract(item)
		if archived {
			sum.Archived++
			continue
		}
		sum.Total++
		switch status {
		case StatusOnline:
			sum.Online++
		case StatusOffline:
			sum.Offline++
		default:
			sum.Unknown++
		}
		if status == StatusOnline && rx != nil && *rx < WeakSignalThresholdDBm {
			sum.WeakSignal++
		}
	}
	return sum
}

func enrichDurations(item *ONU, oltUptimeSec *uint64, now time.Time) {
	item.DisplayName = resolveDisplayName(item.Alias, item.OLTName, item.PONPort, item.ONUNumber, item.MACAddress)

	switch item.Status {
	case StatusOnline:
		if oltUptimeSec != nil {
			val := *oltUptimeSec
			item.UptimeSeconds = &val
		} else if item.StatusChangedAt != nil {
			secs := uint64(maxSeconds(now.Sub(*item.StatusChangedAt)))
			item.UptimeSeconds = &secs
		}
		item.DowntimeSeconds = nil
	case StatusOffline:
		item.UptimeSeconds = nil
		if item.StatusChangedAt != nil {
			secs := uint64(maxSeconds(now.Sub(*item.StatusChangedAt)))
			item.DowntimeSeconds = &secs
		}
	}
}

func maxSeconds(d time.Duration) float64 {
	if d <= 0 {
		return 0
	}
	return d.Seconds()
}
