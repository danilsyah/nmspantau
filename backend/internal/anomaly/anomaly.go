// Package anomaly detects flapping, intermittent, and unstable PPPoE sessions,
// OLT ONUs, and device interfaces from recorded status transition history.
package anomaly

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

type Category string

const (
	CategoryPPPoE     Category = "pppoe"
	CategoryONU       Category = "onu"
	CategoryInterface Category = "interface"
)

func (c Category) Valid() bool {
	switch c {
	case CategoryPPPoE, CategoryONU, CategoryInterface:
		return true
	default:
		return false
	}
}

type Severity string

const (
	SeverityFlapping     Severity = "flapping"
	SeverityIntermittent Severity = "intermittent"
	SeverityUnstable     Severity = "unstable"
)

func (s Severity) Valid() bool {
	switch s {
	case SeverityFlapping, SeverityIntermittent, SeverityUnstable:
		return true
	default:
		return false
	}
}

func severityRank(s Severity) int {
	switch s {
	case SeverityFlapping:
		return 0
	case SeverityIntermittent:
		return 1
	case SeverityUnstable:
		return 2
	default:
		return 3
	}
}

type Window string

const (
	Window1h  Window = "1h"
	Window6h  Window = "6h"
	Window24h Window = "24h"
	Window7d  Window = "7d"
)

func (w Window) Valid() bool {
	switch w {
	case Window1h, Window6h, Window24h, Window7d:
		return true
	default:
		return false
	}
}

func (w Window) Duration() time.Duration {
	switch w {
	case Window1h:
		return time.Hour
	case Window6h:
		return 6 * time.Hour
	case Window7d:
		return 7 * 24 * time.Hour
	default:
		return 24 * time.Hour
	}
}

// Filter narrows anomaly detection results.
type Filter struct {
	Window         Window
	Category       Category
	Severity       Severity
	DeviceID       int64
	MinTransitions int
}

// Transition is one online/offline state change within the inspected window.
type Transition struct {
	Status string    `json:"status"`
	At     time.Time `json:"at"`
}

// Item describes one anomalous PPPoE session, ONU, or device interface.
type Item struct {
	Category          Category     `json:"category"`
	Severity          Severity     `json:"severity"`
	DeviceID          int64        `json:"deviceId"`
	DeviceName        string       `json:"deviceName"`
	SubjectKey        string       `json:"subjectKey"`
	SubjectName       string       `json:"subjectName"`
	Identifier        string       `json:"identifier,omitempty"`
	PONPort           string       `json:"ponPort,omitempty"`
	CurrentStatus     string       `json:"currentStatus"`
	RxPowerDBm        *float64     `json:"rxPowerDbm,omitempty"`
	TxPowerDBm        *float64     `json:"txPowerDbm,omitempty"`
	Transitions       int          `json:"transitions"`
	OfflineCount      int          `json:"offlineCount"`
	OnlineCount       int          `json:"onlineCount"`
	FlapsPerHour      float64      `json:"flapsPerHour"`
	AvgCycleSeconds   *int64       `json:"avgCycleSeconds,omitempty"`
	Reason            string       `json:"reason"`
	FirstEventAt      time.Time    `json:"firstEventAt"`
	LastEventAt       time.Time    `json:"lastEventAt"`
	RecentTransitions []Transition `json:"recentTransitions"`
}

// Summary aggregates anomaly counts across severity and category.
type Summary struct {
	Total            int `json:"total"`
	Flapping         int `json:"flapping"`
	Intermittent     int `json:"intermittent"`
	Unstable         int `json:"unstable"`
	PPPoE            int `json:"pppoe"`
	ONU              int `json:"onu"`
	Interface        int `json:"interface"`
	TotalTransitions int `json:"totalTransitions"`
}

// Report is the full payload returned by GET /api/v1/anomalies.
type Report struct {
	Window      Window    `json:"window"`
	GeneratedAt time.Time `json:"generatedAt"`
	Summary     Summary   `json:"summary"`
	Items       []Item    `json:"items"`
}

// RawEvent represents a single row read from alerts_log.
type RawEvent struct {
	DeviceID    int64
	DeviceName  string
	SubjectType string
	SubjectKey  string
	SubjectName string
	Status      string
	CreatedAt   time.Time
}

// ONUMeta holds live metadata from olt_onus used to enrich ONU anomalies.
type ONUMeta struct {
	DisplayName string
	MACAddress  string
	PONPort     string
	Status      string
	RxPowerDBm  *float64
	TxPowerDBm  *float64
}

// InterfaceMeta holds live metadata from network_interface_metrics.
type InterfaceMeta struct {
	Status   string
	CallerID string
}

type subjectID struct {
	deviceID    int64
	subjectType string
	subjectKey  string
}

const maxRecentTransitions = 10

// DetectCategory classifies a recorded alert subject as pppoe, onu, or interface.
func DetectCategory(subjectType, subjectKey, subjectName string) Category {
	if strings.EqualFold(strings.TrimSpace(subjectType), "onu") {
		return CategoryONU
	}
	if isPPPoESubject(subjectKey) || isPPPoESubject(subjectName) {
		return CategoryPPPoE
	}
	return CategoryInterface
}

func isPPPoESubject(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return strings.HasPrefix(lower, "<pppoe-") || strings.HasPrefix(lower, "pppoe-")
}

// Classify assigns flapping, intermittent, or unstable severity from transition
// frequency and average cycle duration.
func Classify(transitions, offlineCount int, avgCycleSeconds *int64) (Severity, bool) {
	if transitions < 2 {
		return "", false
	}
	if transitions >= 6 || (transitions >= 4 && avgCycleSeconds != nil && *avgCycleSeconds <= 900) {
		return SeverityFlapping, true
	}
	if transitions >= 3 {
		return SeverityIntermittent, true
	}
	if offlineCount >= 1 {
		return SeverityUnstable, true
	}
	return "", false
}

// Aggregate groups chronological alert events into ranked anomaly items.
func Aggregate(
	events []RawEvent,
	onuMeta map[subjectID]ONUMeta,
	ifaceMeta map[subjectID]InterfaceMeta,
	filter Filter,
	now time.Time,
) Report {
	window := filter.Window
	if !window.Valid() {
		window = Window24h
	}
	minTransitions := filter.MinTransitions
	if minTransitions < 2 {
		minTransitions = 2
	}

	type bucket struct {
		deviceID    int64
		deviceName  string
		subjectType string
		subjectKey  string
		subjectName string
		transitions []Transition
	}

	groups := make(map[subjectID]*bucket)
	for _, ev := range events {
		if ev.Status != "online" && ev.Status != "offline" {
			continue
		}
		key := subjectID{
			deviceID:    ev.DeviceID,
			subjectType: ev.SubjectType,
			subjectKey:  ev.SubjectKey,
		}
		b, ok := groups[key]
		if !ok {
			b = &bucket{
				deviceID:    ev.DeviceID,
				deviceName:  ev.DeviceName,
				subjectType: ev.SubjectType,
				subjectKey:  ev.SubjectKey,
				subjectName: ev.SubjectName,
			}
			groups[key] = b
		}
		if strings.TrimSpace(ev.SubjectName) != "" {
			b.subjectName = ev.SubjectName
		}
		b.transitions = append(b.transitions, Transition{
			Status: ev.Status,
			At:     ev.CreatedAt.UTC(),
		})
	}

	windowHours := window.Duration().Hours()
	if windowHours <= 0 {
		windowHours = 24
	}

	items := make([]Item, 0, len(groups))
	for key, b := range groups {
		if len(b.transitions) < minTransitions {
			continue
		}
		sort.Slice(b.transitions, func(i, j int) bool {
			return b.transitions[i].At.Before(b.transitions[j].At)
		})

		offlineCount := 0
		onlineCount := 0
		for _, tr := range b.transitions {
			if tr.Status == "offline" {
				offlineCount++
			} else if tr.Status == "online" {
				onlineCount++
			}
		}

		firstAt := b.transitions[0].At
		lastAt := b.transitions[len(b.transitions)-1].At
		var avgCycle *int64
		if len(b.transitions) >= 2 {
			spanSec := lastAt.Sub(firstAt).Seconds()
			if spanSec < 0 {
				spanSec = 0
			}
			avg := int64(math.Round(spanSec / float64(len(b.transitions)-1)))
			avgCycle = &avg
		}

		severity, anomalous := Classify(len(b.transitions), offlineCount, avgCycle)
		if !anomalous {
			continue
		}

		category := DetectCategory(b.subjectType, b.subjectKey, b.subjectName)
		if filter.Category.Valid() && category != filter.Category {
			continue
		}
		if filter.Severity.Valid() && severity != filter.Severity {
			continue
		}

		subjectName := b.subjectName
		currentStatus := b.transitions[len(b.transitions)-1].Status
		identifier := ""
		ponPort := ""
		var rxPower, txPower *float64

		if category == CategoryONU {
			if meta, ok := onuMeta[key]; ok {
				if meta.DisplayName != "" {
					subjectName = meta.DisplayName
				}
				identifier = strings.ToUpper(strings.TrimSpace(meta.MACAddress))
				ponPort = meta.PONPort
				if meta.Status != "" {
					currentStatus = meta.Status
				}
				rxPower = meta.RxPowerDBm
				txPower = meta.TxPowerDBm
			}
		} else if meta, ok := ifaceMeta[key]; ok {
			identifier = strings.TrimSpace(meta.CallerID)
			if meta.Status != "" {
				currentStatus = meta.Status
			}
		}

		recent := b.transitions
		if len(recent) > maxRecentTransitions {
			recent = recent[len(recent)-maxRecentTransitions:]
		}
		recentCopy := make([]Transition, len(recent))
		copy(recentCopy, recent)

		flapsPerHour := math.Round((float64(len(b.transitions))/windowHours)*10) / 10

		items = append(items, Item{
			Category:          category,
			Severity:          severity,
			DeviceID:          b.deviceID,
			DeviceName:        b.deviceName,
			SubjectKey:        b.subjectKey,
			SubjectName:       subjectName,
			Identifier:        identifier,
			PONPort:           ponPort,
			CurrentStatus:     currentStatus,
			RxPowerDBm:        rxPower,
			TxPowerDBm:        txPower,
			Transitions:       len(b.transitions),
			OfflineCount:      offlineCount,
			OnlineCount:       onlineCount,
			FlapsPerHour:      flapsPerHour,
			AvgCycleSeconds:   avgCycle,
			Reason:            buildReason(severity, len(b.transitions), offlineCount, avgCycle, rxPower),
			FirstEventAt:      firstAt,
			LastEventAt:       lastAt,
			RecentTransitions: recentCopy,
		})
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].Severity != items[j].Severity {
			return severityRank(items[i].Severity) < severityRank(items[j].Severity)
		}
		if items[i].Transitions != items[j].Transitions {
			return items[i].Transitions > items[j].Transitions
		}
		if !items[i].LastEventAt.Equal(items[j].LastEventAt) {
			return items[i].LastEventAt.After(items[j].LastEventAt)
		}
		return items[i].SubjectName < items[j].SubjectName
	})

	summary := Summary{Total: len(items)}
	for _, item := range items {
		summary.TotalTransitions += item.Transitions
		switch item.Severity {
		case SeverityFlapping:
			summary.Flapping++
		case SeverityIntermittent:
			summary.Intermittent++
		case SeverityUnstable:
			summary.Unstable++
		}
		switch item.Category {
		case CategoryPPPoE:
			summary.PPPoE++
		case CategoryONU:
			summary.ONU++
		case CategoryInterface:
			summary.Interface++
		}
	}

	return Report{
		Window:      window,
		GeneratedAt: now.UTC(),
		Summary:     summary,
		Items:       items,
	}
}

func buildReason(severity Severity, transitions, offlineCount int, avgCycleSeconds *int64, rxPower *float64) string {
	parts := make([]string, 0, 3)
	switch severity {
	case SeverityFlapping:
		parts = append(parts, fmt.Sprintf("Flapping berat (%d transisi, %d× putus)", transitions, offlineCount))
	case SeverityIntermittent:
		parts = append(parts, fmt.Sprintf("Putus-sambung berulang (%d transisi, %d× putus)", transitions, offlineCount))
	default:
		parts = append(parts, fmt.Sprintf("Terputus lalu pulih (%d× putus)", offlineCount))
	}
	if avgCycleSeconds != nil && *avgCycleSeconds > 0 {
		parts = append(parts, "rata-rata jeda "+formatShortDuration(*avgCycleSeconds))
	}
	if rxPower != nil && *rxPower < -27.0 {
		parts = append(parts, fmt.Sprintf("redaman Rx lemah (%.2f dBm)", *rxPower))
	}
	return strings.Join(parts, " · ")
}

func formatShortDuration(totalSeconds int64) string {
	if totalSeconds < 60 {
		return fmt.Sprintf("%dd", totalSeconds)
	}
	minutes := totalSeconds / 60
	seconds := totalSeconds % 60
	if minutes < 60 {
		if seconds == 0 {
			return fmt.Sprintf("%dm", minutes)
		}
		return fmt.Sprintf("%dm %dd", minutes, seconds)
	}
	hours := minutes / 60
	remMin := minutes % 60
	if remMin == 0 {
		return fmt.Sprintf("%dj", hours)
	}
	return fmt.Sprintf("%dj %dm", hours, remMin)
}
