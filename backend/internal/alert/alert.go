// Package alert detects ONU and interface online/offline transitions, stores
// them, and delivers notifications through configured gateways (WhatsApp and
// Telegram).
package alert

import (
	"fmt"
	"time"
)

type SourceType string

const (
	SourceONU       SourceType = "onu"
	SourceInterface SourceType = "interface"
)

func (s SourceType) Valid() bool {
	switch s {
	case SourceONU, SourceInterface:
		return true
	default:
		return false
	}
}

type Status string

const (
	StatusOnline  Status = "online"
	StatusOffline Status = "offline"
)

func (s Status) Valid() bool {
	switch s {
	case StatusOnline, StatusOffline:
		return true
	default:
		return false
	}
}

// Event is one state change worth notifying.
type Event struct {
	ID          int64      `json:"id"`
	DeviceID    int64      `json:"deviceId"`
	DeviceName  string     `json:"deviceName"`
	Source      SourceType `json:"source"`
	SubjectKey  string     `json:"subjectKey"`
	SubjectName string     `json:"subjectName"`
	Status      Status     `json:"status"`
	Message       string     `json:"message"`
	SentToWA      bool       `json:"sentToWa"`
	SentAt        *time.Time `json:"sentAt"`
	Error         string     `json:"error,omitempty"`
	SentToTG      bool       `json:"sentToTelegram"`
	TelegramAt    *time.Time `json:"telegramSentAt"`
	TelegramError string     `json:"telegramError,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
}

var jakarta = time.FixedZone("WIB", 7*60*60)

var monthNames = [...]string{
	"Jan", "Feb", "Mar", "Apr", "Mei", "Jun",
	"Jul", "Agu", "Sep", "Okt", "Nov", "Des",
}

// BuildMessage renders the WhatsApp notification body.
func BuildMessage(event Event, at time.Time) string {
	label := "ONU"
	if event.Source == SourceInterface {
		label = "Interface"
	}
	state := "Online"
	if event.Status == StatusOffline {
		state = "Offline"
	}
	local := at.In(jakarta)
	timestamp := fmt.Sprintf(
		"%02d %s %d %02d.%02d WIB",
		local.Day(), monthNames[local.Month()-1], local.Year(), local.Hour(), local.Minute(),
	)
	return fmt.Sprintf(
		"[RT/RWNet] %s %s\nPerangkat: %s\nSubjek: %s\nWaktu: %s",
		label,
		state,
		event.DeviceName,
		event.SubjectName,
		timestamp,
	)
}

func metricType(source SourceType) string {
	return string(source) + "_status"
}

func alertableStatus(status string) (Status, bool) {
	switch status {
	case string(StatusOnline):
		return StatusOnline, true
	case string(StatusOffline):
		return StatusOffline, true
	default:
		return "", false
	}
}
