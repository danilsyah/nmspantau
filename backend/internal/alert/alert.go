// Package alert detects ONU and interface online/offline transitions, stores
// them, and delivers notifications through configured gateways (WhatsApp and
// Telegram).
package alert

import (
	"fmt"
	"strings"
	"time"

	"nmsjaringanku/backend/internal/anomaly"
	"nmsjaringanku/backend/internal/appsettings"
	"nmsjaringanku/backend/internal/subscribers"
)

type SourceType string

const (
	SourceDevice     SourceType = "device"
	SourceONU        SourceType = "onu"
	SourceInterface  SourceType = "interface"
	SourceAnomaly    SourceType = "anomaly"
	SourceSubscriber SourceType = "subscriber"
)

func (s SourceType) Valid() bool {
	switch s {
	case SourceDevice, SourceONU, SourceInterface, SourceAnomaly, SourceSubscriber:
		return true
	default:
		return false
	}
}

type Status string

const (
	StatusOnline  Status = "online"
	StatusOffline Status = "offline"
	StatusAnomaly Status = "anomaly"
)

func (s Status) Valid() bool {
	switch s {
	case StatusOnline, StatusOffline, StatusAnomaly:
		return true
	default:
		return false
	}
}

// Event is one state change worth notifying.
type Event struct {
	ID                int64      `json:"id"`
	DeviceID          int64      `json:"deviceId"`
	DeviceName        string     `json:"deviceName"`
	DeviceType        string     `json:"deviceType,omitempty"`
	DeviceIP          string     `json:"deviceIp,omitempty"`
	Source            SourceType `json:"source"`
	SubjectKey        string     `json:"subjectKey"`
	SubjectName       string     `json:"subjectName"`
	MACAddress        string     `json:"macAddress,omitempty"`
	CallerID          string     `json:"callerId,omitempty"`
	Status            Status     `json:"status"`
	RxPowerDBm        *float64   `json:"rxPowerDbm,omitempty"`
	TxPowerDBm        *float64   `json:"txPowerDbm,omitempty"`
	PowerIsLastKnown  bool       `json:"-"`
	DowntimeStartedAt *time.Time `json:"-"`
	DowntimeSeconds   *uint64    `json:"-"`
	Message           string     `json:"message"`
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
// brand header and, for ONU/device events, optical power or downtime details.
func BuildMessageWithBrand(event Event, brand string, at time.Time) string {
	brand = strings.TrimSpace(brand)
	if brand == "" {
		brand = appsettings.DefaultBrandName
	}

	if event.Source == SourceDevice {
		return buildDeviceMessage(event, brand, at)
	}

	label := "ONU"
	subjectIcon := "📡"
	if event.Source == SourceInterface {
		label = "Interface"
		subjectIcon = "🔌"
		if isPPPoEName(event.SubjectName) || isPPPoEName(event.SubjectKey) {
			subjectIcon = "🌐"
		}
	}
	state := "Online"
	statusIcon := "🟢"
	if event.Status == StatusOffline {
		state = "Offline"
		statusIcon = "🔴"
	}
	local := at.In(jakarta)
	timestamp := fmt.Sprintf(
		"%02d %s %d %02d.%02d WIB",
		local.Day(), monthNames[local.Month()-1], local.Year(), local.Hour(), local.Minute(),
	)

	lines := []string{
		fmt.Sprintf("%s [%s] %s %s", statusIcon, brand, label, state),
		fmt.Sprintf("🖥️ Perangkat: %s", event.DeviceName),
		fmt.Sprintf("%s Subjek: %s", subjectIcon, event.SubjectName),
	}
	if event.Source == SourceONU {
		mac := strings.ToUpper(strings.TrimSpace(event.MACAddress))
		if mac == "" {
			mac = "-"
		}
		lines = append(lines, fmt.Sprintf("🔗 MAC Address: %s", mac))

		powerLabel := "Redaman"
		if event.PowerIsLastKnown {
			powerLabel = "Redaman terakhir"
		}
		lines = append(lines, fmt.Sprintf(
			"📶 %s: Rx %s | Tx %s",
			powerLabel,
			formatDBm(event.RxPowerDBm),
			formatDBm(event.TxPowerDBm),
		))
	} else if callerID := strings.TrimSpace(event.CallerID); callerID != "" {
		lines = append(lines, fmt.Sprintf("🏷️ Caller ID: %s", callerID))
	}
	lines = append(lines, fmt.Sprintf("🕒 Waktu: %s", timestamp))
	return strings.Join(lines, "\n")
}

func buildDeviceMessage(event Event, brand string, at time.Time) string {
	formatWIB := func(t time.Time) string {
		local := t.In(jakarta)
		return fmt.Sprintf(
			"%02d %s %d %02d.%02d WIB",
			local.Day(), monthNames[local.Month()-1], local.Year(), local.Hour(), local.Minute(),
		)
	}

	devName := strings.TrimSpace(event.DeviceName)
	if devName == "" {
		devName = strings.TrimSpace(event.SubjectName)
	}
	devType := formatDeviceTypeLabel(event.DeviceType)
	devIP := strings.TrimSpace(event.DeviceIP)

	if event.Status == StatusOffline {
		downAt := at
		if event.DowntimeStartedAt != nil && !event.DowntimeStartedAt.IsZero() {
			downAt = *event.DowntimeStartedAt
		}
		lines := []string{
			fmt.Sprintf("🔴 [%s] Perangkat Down", brand),
			fmt.Sprintf("🖥️ Perangkat: %s", devName),
			fmt.Sprintf("📦 Jenis: %s", devType),
		}
		if devIP != "" {
			lines = append(lines, fmt.Sprintf("🌐 IP Address: %s", devIP))
		}
		lines = append(lines, fmt.Sprintf("⏱️ Waktu Down: %s", formatWIB(downAt)))
		return strings.Join(lines, "\n")
	}

	lines := []string{
		fmt.Sprintf("🟢 [%s] Perangkat Online Kembali", brand),
		fmt.Sprintf("🖥️ Perangkat: %s", devName),
		fmt.Sprintf("📦 Jenis: %s", devType),
	}
	if devIP != "" {
		lines = append(lines, fmt.Sprintf("🌐 IP Address: %s", devIP))
	}
	if event.DowntimeSeconds != nil {
		lines = append(lines, fmt.Sprintf("⏳ Lama Downtime: %s", formatDurationID(*event.DowntimeSeconds)))
	}
	if event.DowntimeStartedAt != nil && !event.DowntimeStartedAt.IsZero() {
		lines = append(lines, fmt.Sprintf("📅 Mulai Down: %s", formatWIB(*event.DowntimeStartedAt)))
	}
	lines = append(lines, fmt.Sprintf("🕒 Waktu Pulih: %s", formatWIB(at)))
	return strings.Join(lines, "\n")
}

func formatDeviceTypeLabel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "router":
		return "Router"
	case "switch":
		return "Switch"
	case "olt":
		return "OLT"
	case "onu":
		return "ONU"
	default:
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			return trimmed
		}
		return "Perangkat"
	}
}

func formatDurationID(totalSeconds uint64) string {
	if totalSeconds == 0 {
		return "< 1d"
	}
	days := totalSeconds / 86400
	hours := (totalSeconds % 86400) / 3600
	minutes := (totalSeconds % 3600) / 60
	seconds := totalSeconds % 60

	parts := make([]string, 0, 3)
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%dh", days))
	}
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%dj", hours))
	}
	if minutes > 0 {
		parts = append(parts, fmt.Sprintf("%dm", minutes))
	}
	if seconds > 0 && days == 0 {
		parts = append(parts, fmt.Sprintf("%dd", seconds))
	}
	if len(parts) == 0 {
		return fmt.Sprintf("%dd", seconds)
	}
	return strings.Join(parts, " ")
}

func isPPPoEName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return strings.HasPrefix(lower, "<pppoe-") || strings.HasPrefix(lower, "pppoe-")
}

func formatDBm(value *float64) string {
	if value == nil {
		return "-"
	}
	return fmt.Sprintf("%.2f dBm", *value)
}

// BuildAnomalyMessageWithBrand renders a notification body for a detected
// flapping or intermittent PPPoE, ONU, or interface anomaly.
func BuildAnomalyMessageWithBrand(item anomaly.Item, window anomaly.Window, brand string, at time.Time) string {
	brand = strings.TrimSpace(brand)
	if brand == "" {
		brand = appsettings.DefaultBrandName
	}

	severityLabel := "Intermittent"
	severityIcon := "⚠️"
	if item.Severity == anomaly.SeverityFlapping {
		severityLabel = "Flapping"
		severityIcon = "🚨"
	}

	categoryLabel := "Interface"
	subjectIcon := "🔌"
	switch item.Category {
	case anomaly.CategoryPPPoE:
		categoryLabel = "PPPoE"
		subjectIcon = "🌐"
	case anomaly.CategoryONU:
		categoryLabel = "ONU"
		subjectIcon = "📡"
	}

	subjectLine := item.SubjectName
	if item.Category == anomaly.CategoryONU && strings.TrimSpace(item.PONPort) != "" &&
		!strings.Contains(strings.ToLower(subjectLine), strings.ToLower(item.PONPort)) {
		subjectLine = fmt.Sprintf("%s (PON %s)", subjectLine, item.PONPort)
	}

	statusLabel := "⚪ Tidak diketahui"
	switch item.CurrentStatus {
	case "online":
		statusLabel = "🟢 Online"
	case "offline":
		statusLabel = "🔴 Offline"
	}

	local := at.In(jakarta)
	timestamp := fmt.Sprintf(
		"%02d %s %d %02d.%02d WIB",
		local.Day(), monthNames[local.Month()-1], local.Year(), local.Hour(), local.Minute(),
	)

	lines := []string{
		fmt.Sprintf("%s [%s] Anomali %s · %s", severityIcon, brand, severityLabel, categoryLabel),
		fmt.Sprintf("🖥️ Perangkat: %s", item.DeviceName),
		fmt.Sprintf("%s Subjek: %s", subjectIcon, subjectLine),
	}
	if id := strings.TrimSpace(item.Identifier); id != "" {
		switch item.Category {
		case anomaly.CategoryONU:
			lines = append(lines, fmt.Sprintf("🔗 MAC Address: %s", strings.ToUpper(id)))
		case anomaly.CategoryPPPoE:
			lines = append(lines, fmt.Sprintf("🏷️ Caller ID: %s", id))
		}
	}
	lines = append(lines, fmt.Sprintf("📌 Status saat ini: %s", statusLabel))
	if item.Category == anomaly.CategoryONU && (item.RxPowerDBm != nil || item.TxPowerDBm != nil) {
		lines = append(lines, fmt.Sprintf("📶 Redaman: Rx %s | Tx %s", formatDBm(item.RxPowerDBm), formatDBm(item.TxPowerDBm)))
	}
	lines = append(lines,
		fmt.Sprintf("📈 Indikasi: %s", item.Reason),
		fmt.Sprintf("⏱️ Rentang pantau: %s", anomalyWindowLabel(window)),
		fmt.Sprintf("🕒 Waktu: %s", timestamp),
	)
	return strings.Join(lines, "\n")
}

func anomalyWindowLabel(window anomaly.Window) string {
	switch window {
	case anomaly.Window1h:
		return "1 jam terakhir"
	case anomaly.Window6h:
		return "6 jam terakhir"
	case anomaly.Window7d:
		return "7 hari terakhir"
	default:
		return "24 jam terakhir"
	}
}

// BuildSubscriberDropMessageWithBrand renders a notification for a mass drop in
// active PPPoE or Hotspot sessions on one router.
func BuildSubscriberDropMessageWithBrand(
	deviceName string,
	service subscribers.ServiceType,
	currentCount, peakCount, thresholdPct, minSessions int,
	brand string,
	at time.Time,
) string {
	brand = strings.TrimSpace(brand)
	if brand == "" {
		brand = appsettings.DefaultBrandName
	}
	serviceLabel := subscribers.ServiceLabel(service)
	dropPct := 0.0
	if peakCount > 0 {
		dropPct = float64(peakCount-currentCount) * 100.0 / float64(peakCount)
	}
	local := at.In(jakarta)
	timestamp := fmt.Sprintf(
		"%02d %s %d %02d.%02d WIB",
		local.Day(), monthNames[local.Month()-1], local.Year(), local.Hour(), local.Minute(),
	)

	lines := []string{
		fmt.Sprintf("🚨 [%s] Penurunan Massal %s", brand, serviceLabel),
		fmt.Sprintf("🖥️ Perangkat: %s", deviceName),
		fmt.Sprintf("👥 Layanan: %s Aktif", serviceLabel),
		fmt.Sprintf("📉 Jumlah aktif: %d dari %d sesi (-%.1f%%)", currentCount, peakCount, dropPct),
		fmt.Sprintf("🎯 Ambang: turun ≥ %d%% dari puncak 5 menit terakhir (min. %d sesi)", thresholdPct, minSessions),
		fmt.Sprintf("🕒 Waktu: %s", timestamp),
	}
	return strings.Join(lines, "\n")
}

// BuildSubscriberRecoveredMessageWithBrand renders a recovery notification once
// active sessions return to >= 90% of the pre-drop baseline.
func BuildSubscriberRecoveredMessageWithBrand(
	deviceName string,
	service subscribers.ServiceType,
	currentCount, baselinePeak int,
	brand string,
	at time.Time,
) string {
	brand = strings.TrimSpace(brand)
	if brand == "" {
		brand = appsettings.DefaultBrandName
	}
	serviceLabel := subscribers.ServiceLabel(service)
	ratioPct := 100.0
	if baselinePeak > 0 {
		ratioPct = float64(currentCount) * 100.0 / float64(baselinePeak)
	}
	local := at.In(jakarta)
	timestamp := fmt.Sprintf(
		"%02d %s %d %02d.%02d WIB",
		local.Day(), monthNames[local.Month()-1], local.Year(), local.Hour(), local.Minute(),
	)

	lines := []string{
		fmt.Sprintf("✅ [%s] Pelanggan %s Pulih", brand, serviceLabel),
		fmt.Sprintf("🖥️ Perangkat: %s", deviceName),
		fmt.Sprintf("👥 Layanan: %s Aktif", serviceLabel),
		fmt.Sprintf("📈 Jumlah aktif: %d dari %d sesi (%.1f%%)", currentCount, baselinePeak, ratioPct),
		fmt.Sprintf("🕒 Waktu: %s", timestamp),
	}
	return strings.Join(lines, "\n")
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
