// Package alert detects ONU and interface online/offline transitions, stores
// them, and delivers notifications through configured gateways (WhatsApp and
// Telegram).
package alert

import (
	"fmt"
	"strings"
	"time"

	"nmsjaringanku/backend/internal/appsettings"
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
	ID               int64      `json:"id"`
	DeviceID         int64      `json:"deviceId"`
	DeviceName       string     `json:"deviceName"`
	Source           SourceType `json:"source"`
	SubjectKey       string     `json:"subjectKey"`
	SubjectName      string     `json:"subjectName"`
	MACAddress       string     `json:"macAddress,omitempty"`
	CallerID         string     `json:"callerId,omitempty"`
	Status           Status     `json:"status"`
	RxPowerDBm       *float64   `json:"rxPowerDbm,omitempty"`
	TxPowerDBm       *float64   `json:"txPowerDbm,omitempty"`
	PowerIsLastKnown bool       `json:"-"`
	Message          string     `json:"message"`
	SentToWA         bool       `json:"sentToWa"`
	SentAt           *time.Time `json:"sentAt"`
	Error            string     `json:"error,omitempty"`
	SentToTG         bool       `json:"sentToTelegram"`
	TelegramAt       *time.Time `json:"telegramSentAt"`
	TelegramError    string     `json:"telegramError,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
}

var jakarta = time.FixedZone("WIB", 7*60*60)

var monthNames = [...]string{
	"Jan", "Feb", "Mar", "Apr", "Mei", "Jun",
	"Jul", "Agu", "Sep", "Okt", "Nov", "Des",
}

// BuildMessage renders the notification body using the default brand name.
func BuildMessage(event Event, at time.Time) string {
	return BuildMessageWithBrand(event, appsettings.DefaultBrandName, at)
}

// BuildMessageWithBrand renders the notification body with the configured WiFi
// brand header and, for ONU events, optical Rx/Tx power readings.
func BuildMessageWithBrand(event Event, brand string, at time.Time) string {
	brand = strings.TrimSpace(brand)
	if brand == "" {
		brand = appsettings.DefaultBrandName
	}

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

	lines := []string{
		fmt.Sprintf("[%s] %s %s", brand, label, state),
		fmt.Sprintf("Perangkat: %s", event.DeviceName),
		fmt.Sprintf("Subjek: %s", event.SubjectName),
	}
	if event.Source == SourceONU {
		mac := strings.ToUpper(strings.TrimSpace(event.MACAddress))
		if mac == "" {
			mac = "-"
		}
		lines = append(lines, fmt.Sprintf("MAC Address: %s", mac))

		powerLabel := "Redaman"
		if event.PowerIsLastKnown {
			powerLabel = "Redaman terakhir"
		}
		lines = append(lines, fmt.Sprintf(
			"%s: Rx %s | Tx %s",
			powerLabel,
			formatDBm(event.RxPowerDBm),
			formatDBm(event.TxPowerDBm),
		))
	} else if callerID := strings.TrimSpace(event.CallerID); callerID != "" {
		lines = append(lines, fmt.Sprintf("Caller ID: %s", callerID))
	}
	lines = append(lines, fmt.Sprintf("Waktu: %s", timestamp))
	return strings.Join(lines, "\n")
}

func formatDBm(value *float64) string {
	if value == nil {
		return "-"
	}
	return fmt.Sprintf("%.2f dBm", *value)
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
