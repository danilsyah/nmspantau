// Package nocreport aggregates daily telemetry rollups, incident logs, ONU
// optical health, and NOC task completion into executive and operational NOC
// reports across custom date ranges, monthly, and yearly periods.
package nocreport

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

var jakarta = time.FixedZone("WIB", 7*60*60)

var monthNames = [...]string{
	"Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

var shortMonths = [...]string{
	"Jan", "Feb", "Mar", "Apr", "Mei", "Jun",
	"Jul", "Agu", "Sep", "Okt", "Nov", "Des",
}

type Mode string

const (
	ModeRange   Mode = "range"
	ModeMonthly Mode = "monthly"
	ModeYearly  Mode = "yearly"
)

func (m Mode) Valid() bool {
	switch m {
	case ModeRange, ModeMonthly, ModeYearly:
		return true
	default:
		return false
	}
}

type Filter struct {
	Mode          Mode
	From          string // YYYY-MM-DD (WIB)
	To            string // YYYY-MM-DD (WIB)
	Year          int
	Month         int // 1..12
	DeviceID      int64
	InterfaceName string
}

type ResolvedPeriod struct {
	Mode      Mode      `json:"mode"`
	Label     string    `json:"label"`
	FromDate  string    `json:"fromDate"`
	ToDate    string    `json:"toDate"`
	GroupBy   string    `json:"groupBy"` // "day" or "month"
	StartUTC  time.Time `json:"-"`
	EndUTC    time.Time `json:"-"` // exclusive
	DaysCount int       `json:"daysCount"`
}

type HealthBreakdown struct {
	Availability float64 `json:"availability"`
	Internet     float64 `json:"internet"`
	Stability    float64 `json:"stability"`
	Optical      float64 `json:"optical"`
}

type HealthSummary struct {
	Score     float64         `json:"score"`
	Grade     string          `json:"grade"`
	Label     string          `json:"label"`
	Breakdown HealthBreakdown `json:"breakdown"`
}

type PingTargetReport struct {
	TargetKey     string   `json:"targetKey"`
	TargetName    string   `json:"targetName"`
	TargetHost    string   `json:"targetHost"`
	CheckCount    int      `json:"checkCount"`
	UptimePct     float64  `json:"uptimePct"`
	AvgLatencyMs  *float64 `json:"avgLatencyMs"`
	MaxLatencyMs  *float64 `json:"maxLatencyMs"`
	AvgPacketLoss *float64 `json:"avgPacketLoss"`
}

type InternetQuality struct {
	DeviceUptimePct *float64           `json:"deviceUptimePct"`
	AvgLatencyMs    *float64           `json:"avgLatencyMs"`
	MaxLatencyMs    *float64           `json:"maxLatencyMs"`
	AvgPacketLoss   *float64           `json:"avgPacketLoss"`
	TotalSamples    int                `json:"totalSamples"`
	TotalPingChecks int                `json:"totalPingChecks"`
	PingSources     []string           `json:"pingSources"`
	PingTargets     []PingTargetReport `json:"pingTargets"`
}

type SubscriberQuality struct {
	AvgPPPoE      float64 `json:"avgPppoe"`
	MaxPPPoE      int     `json:"maxPppoe"`
	AvgHotspot    float64 `json:"avgHotspot"`
	MaxHotspot    int     `json:"maxHotspot"`
	AvgTotal      float64 `json:"avgTotal"`
	MaxTotal      int     `json:"maxTotal"`
	ONUTotal      int     `json:"onuTotal"`
	ONUOnline     int     `json:"onuOnline"`
	ONUOffline    int     `json:"onuOffline"`
	ONUWeakSignal int     `json:"onuWeakSignal"`
	ONUOnlinePct  float64 `json:"onuOnlinePct"`
}

type UnstableSubject struct {
	DeviceID             int64     `json:"deviceId"`
	DeviceName           string    `json:"deviceName"`
	Category             string    `json:"category"` // pppoe, onu, interface
	SubjectKey           string    `json:"subjectKey"`
	SubjectName          string    `json:"subjectName"`
	MACAddress           string    `json:"macAddress,omitempty"`
	Transitions          int       `json:"transitions"`
	PeakDailyTransitions int       `json:"peakDailyTransitions"`
	OfflineCount         int       `json:"offlineCount"`
	OnlineCount          int       `json:"onlineCount"`
	Severity             string    `json:"severity"` // flapping, intermittent
	LastEventAt          time.Time `json:"lastEventAt"`
}

type StabilitySummary struct {
	TotalIncidents            int               `json:"totalIncidents"`
	OfflineEvents             int               `json:"offlineEvents"`
	OnlineEvents              int               `json:"onlineEvents"`
	FlappingSubjects          int               `json:"flappingSubjects"`
	IntermittentSubjects      int               `json:"intermittentSubjects"`
	ActiveDays                int               `json:"activeDays"`
	AvgDailyFlapping          float64           `json:"avgDailyFlapping"`
	AvgDailyIntermittent      float64           `json:"avgDailyIntermittent"`
	AvgDailyInfraFlapping     float64           `json:"avgDailyInfraFlapping"`
	AvgDailyInfraIntermittent float64           `json:"avgDailyInfraIntermittent"`
	PopulationBase            int               `json:"populationBase"`
	TopUnstable               []UnstableSubject `json:"topUnstable"`
}

type UplinkTrafficItem struct {
	DeviceID      int64  `json:"deviceId"`
	DeviceName    string `json:"deviceName"`
	InterfaceName string `json:"interfaceName"`
	AvgRxBps      uint64 `json:"avgRxBps"`
	MaxRxBps      uint64 `json:"maxRxBps"`
	AvgTxBps      uint64 `json:"avgTxBps"`
	MaxTxBps      uint64 `json:"maxTxBps"`
}

type TrafficSummary struct {
	AvgRxBps          uint64              `json:"avgRxBps"`
	MaxRxBps          uint64              `json:"maxRxBps"`
	AvgTxBps          uint64              `json:"avgTxBps"`
	MaxTxBps          uint64              `json:"maxTxBps"`
	SourceLabel       string              `json:"sourceLabel"`
	SourceMode        string              `json:"sourceMode"` // "interface" | "uplink_configured" | "uplink_auto" | "device_fallback"
	ConfiguredUplink  string              `json:"configuredUplink,omitempty"`
	ConfiguredUplinks []string            `json:"configuredUplinks,omitempty"`
	UplinkBreakdown   []UplinkTrafficItem `json:"uplinkBreakdown,omitempty"`
}

// UplinkCandidate describes an active interface considered when auto-selecting
// a device's primary uplink throughput port.
type UplinkCandidate struct {
	Name     string
	MaxRxBps uint64
	MaxTxBps uint64
	AvgRxBps uint64
	AvgTxBps uint64
}

type TaskSummary struct {
	CreatedInPeriod   int `json:"createdInPeriod"`
	CompletedInPeriod int `json:"completedInPeriod"`
	ActiveNow         int `json:"activeNow"`
	OverdueNow        int `json:"overdueNow"`
}

type DeviceDowntimeReport struct {
	DeviceID        int64      `json:"deviceId"`
	DeviceName      string     `json:"deviceName"`
	DeviceType      string     `json:"deviceType"`
	IPAddress       string     `json:"ipAddress"`
	CurrentStatus   string     `json:"currentStatus"`
	TotalSamples    int        `json:"totalSamples"`
	OfflineSamples  int        `json:"offlineSamples"`
	UptimePct       *float64   `json:"uptimePct"`
	DownCount       int        `json:"downCount"`
	DowntimeSeconds uint64     `json:"downtimeSeconds"`
	LastOfflineAt   *time.Time `json:"lastOfflineAt,omitempty"`
}

type TrendBucket struct {
	Bucket        string   `json:"bucket"` // YYYY-MM-DD or YYYY-MM
	Label         string   `json:"label"`
	UptimePct     *float64 `json:"uptimePct"`
	AvgLatencyMs  *float64 `json:"avgLatencyMs"`
	AvgPacketLoss *float64 `json:"avgPacketLoss"`
	AvgPPPoE      float64  `json:"avgPppoe"`
	MaxPPPoE      int      `json:"maxPppoe"`
	AvgHotspot    float64  `json:"avgHotspot"`
	MaxHotspot    int      `json:"maxHotspot"`
	Incidents     int      `json:"incidents"`
	AvgRxBps      uint64   `json:"avgRxBps"`
	AvgTxBps      uint64   `json:"avgTxBps"`
}

type Report struct {
	Period              ResolvedPeriod    `json:"period"`
	DeviceID            int64             `json:"deviceId"`
	DeviceName          string            `json:"deviceName"`
	InterfaceName       string            `json:"interfaceName"`
	AvailableInterfaces []string          `json:"availableInterfaces"`
	Health              HealthSummary     `json:"health"`
	Internet            InternetQuality   `json:"internet"`
	Subscribers         SubscriberQuality `json:"subscribers"`
	Stability           StabilitySummary  `json:"stability"`
	Traffic             TrafficSummary         `json:"traffic"`
	Tasks               TaskSummary            `json:"tasks"`
	DeviceDowntimes     []DeviceDowntimeReport `json:"deviceDowntimes"`
	Series              []TrendBucket          `json:"series"`
	GeneratedAt         time.Time              `json:"generatedAt"`
}

// ResolvePeriod turns a user filter into concrete WIB date bounds and UTC timestamps.
func ResolvePeriod(filter Filter, now time.Time) (ResolvedPeriod, error) {
	nowWIB := now.In(jakarta)
	mode := filter.Mode
	if mode == "" {
		mode = ModeMonthly
	}
	if !mode.Valid() {
		return ResolvedPeriod{}, fmt.Errorf("mode tidak valid: %s", mode)
	}

	var startWIB, endWIB time.Time
	var label, groupBy string

	switch mode {
	case ModeYearly:
		year := filter.Year
		if year == 0 {
			year = nowWIB.Year()
		}
		if year < 2020 || year > 2100 {
			return ResolvedPeriod{}, fmt.Errorf("tahun tidak valid")
		}
		startWIB = time.Date(year, time.January, 1, 0, 0, 0, 0, jakarta)
		endWIB = startWIB.AddDate(1, 0, 0)
		label = fmt.Sprintf("Tahun %d", year)
		groupBy = "month"

	case ModeMonthly:
		year := filter.Year
		if year == 0 {
			year = nowWIB.Year()
		}
		month := filter.Month
		if month == 0 {
			month = int(nowWIB.Month())
		}
		if year < 2020 || year > 2100 || month < 1 || month > 12 {
			return ResolvedPeriod{}, fmt.Errorf("bulan atau tahun tidak valid")
		}
		startWIB = time.Date(year, time.Month(month), 1, 0, 0, 0, 0, jakarta)
		endWIB = startWIB.AddDate(0, 1, 0)
		label = fmt.Sprintf("%s %d", monthNames[month-1], year)
		groupBy = "day"

	default: // ModeRange
		var err error
		if strings.TrimSpace(filter.From) == "" && strings.TrimSpace(filter.To) == "" {
			endDay := time.Date(nowWIB.Year(), nowWIB.Month(), nowWIB.Day(), 0, 0, 0, 0, jakarta)
			startWIB = endDay.AddDate(0, 0, -6)
			endWIB = endDay.AddDate(0, 0, 1)
		} else {
			startWIB, err = time.ParseInLocation("2006-01-02", strings.TrimSpace(filter.From), jakarta)
			if err != nil {
				return ResolvedPeriod{}, fmt.Errorf("format tanggal mulai harus YYYY-MM-DD")
			}
			toWIB, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(filter.To), jakarta)
			if err != nil {
				return ResolvedPeriod{}, fmt.Errorf("format tanggal akhir harus YYYY-MM-DD")
			}
			if toWIB.Before(startWIB) {
				return ResolvedPeriod{}, fmt.Errorf("tanggal akhir tidak boleh sebelum tanggal mulai")
			}
			endWIB = toWIB.AddDate(0, 0, 1)
		}
		days := int(endWIB.Sub(startWIB).Hours() / 24)
		if days > 366 {
			return ResolvedPeriod{}, fmt.Errorf("rentang tanggal maksimal 366 hari")
		}
		lastDay := endWIB.AddDate(0, 0, -1)
		label = fmt.Sprintf("%02d %s %d – %02d %s %d",
			startWIB.Day(), shortMonths[startWIB.Month()-1], startWIB.Year(),
			lastDay.Day(), shortMonths[lastDay.Month()-1], lastDay.Year(),
		)
		groupBy = "day"
		if days > 62 {
			groupBy = "month"
		}
	}

	lastDay := endWIB.AddDate(0, 0, -1)
	daysCount := max(1, int(math.Round(endWIB.Sub(startWIB).Hours()/24)))

	return ResolvedPeriod{
		Mode:      mode,
		Label:     label,
		FromDate:  startWIB.Format("2006-01-02"),
		ToDate:    lastDay.Format("2006-01-02"),
		GroupBy:   groupBy,
		StartUTC:  startWIB.UTC(),
		EndUTC:    endWIB.UTC(),
		DaysCount: daysCount,
	}, nil
}

// ComputeHealthScore derives a 0–100 composite network health score and A–D grade.
func ComputeHealthScore(internet InternetQuality, sub SubscriberQuality, stab StabilitySummary, daysCount int) HealthSummary {
	availability := 100.0
	if internet.DeviceUptimePct != nil {
		// 100% uptime -> 100, 99% -> 95, 95% -> 75, <= 80% -> 0
		availability = clampScore(100.0 - (100.0-*internet.DeviceUptimePct)*5.0)
	}

	internetScore := 100.0
	hasInternet := internet.TotalPingChecks > 0 || internet.AvgPacketLoss != nil
	if hasInternet {
		if internet.AvgPacketLoss != nil {
			// 1% packet loss costs 12 pts
			internetScore -= *internet.AvgPacketLoss * 12.0
		}
		if internet.AvgLatencyMs != nil && *internet.AvgLatencyMs > 30 {
			// Every 10ms above 30ms costs 2.5 pts
			internetScore -= (*internet.AvgLatencyMs - 30.0) * 0.25
		}
		internetScore = clampScore(internetScore)
	}

	stabilityScore := 100.0
	if daysCount < 1 {
		daysCount = 1
	}
	pop := float64(stab.PopulationBase)
	if pop < 20 {
		pop = math.Max(50.0, math.Round(sub.AvgPPPoE)+float64(sub.ONUTotal))
	}
	avgFlap := stab.AvgDailyFlapping
	avgInter := stab.AvgDailyIntermittent
	if avgFlap == 0 && avgInter == 0 && (stab.FlappingSubjects > 0 || stab.IntermittentSubjects > 0) {
		avgFlap = float64(stab.FlappingSubjects) / float64(daysCount)
		avgInter = float64(stab.IntermittentSubjects) / float64(daysCount)
	}
	endUserFlap := math.Max(0, avgFlap-stab.AvgDailyInfraFlapping)
	endUserInter := math.Max(0, avgInter-stab.AvgDailyInfraIntermittent)
	// Physical uplink/trunk interfaces carry 3x the weight of individual customer connections.
	weightedFlap := endUserFlap + 3.0*stab.AvgDailyInfraFlapping
	weightedInter := endUserInter + 3.0*stab.AvgDailyInfraIntermittent
	effectiveDailyUnits := weightedFlap*2.0 + weightedInter*1.0
	instabilityPct := (effectiveDailyUnits / pop) * 100.0
	stabilityScore = clampScore(100.0 - instabilityPct*6.5)

	opticalScore := 100.0
	hasOptical := sub.ONUTotal > 0
	if hasOptical {
		weakPct := float64(sub.ONUWeakSignal) * 100.0 / float64(sub.ONUTotal)
		offlinePct := float64(sub.ONUOffline) * 100.0 / float64(sub.ONUTotal)
		opticalScore = clampScore(100.0 - offlinePct*1.5 - weakPct*1.0)
	}

	var score float64
	switch {
	case hasInternet && hasOptical:
		score = availability*0.30 + internetScore*0.30 + stabilityScore*0.25 + opticalScore*0.15
	case hasInternet && !hasOptical:
		score = availability*0.35 + internetScore*0.35 + stabilityScore*0.30
	case !hasInternet && hasOptical:
		score = availability*0.40 + stabilityScore*0.35 + opticalScore*0.25
	default:
		score = availability*0.55 + stabilityScore*0.45
	}
	score = math.Round(score*10) / 10

	grade := "A"
	label := "Sangat Baik"
	switch {
	case score >= 90:
		grade = "A"
		label = "Sangat Baik"
	case score >= 80:
		grade = "B"
		label = "Baik"
	case score >= 65:
		grade = "C"
		label = "Perlu Perhatian"
	default:
		grade = "D"
		label = "Kritis"
	}

	return HealthSummary{
		Score: score,
		Grade: grade,
		Label: label,
		Breakdown: HealthBreakdown{
			Availability: math.Round(availability*10) / 10,
			Internet:     math.Round(internetScore*10) / 10,
			Stability:    math.Round(stabilityScore*10) / 10,
			Optical:      math.Round(opticalScore*10) / 10,
		},
	}
}

func clampScore(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// RenderCSV exports the NOC report as UTF-8 CSV (with BOM for Excel compatibility).
func RenderCSV(r Report) ([]byte, error) {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)

	scope := "Semua Perangkat"
	if r.DeviceName != "" {
		scope = r.DeviceName
		if r.InterfaceName != "" {
			scope += " · Interface: " + r.InterfaceName
		}
	}

	rows := [][]string{
		{"LAPORAN KUALITAS JARINGAN NOC"},
		{"Periode", r.Period.Label, "Dari", r.Period.FromDate, "Sampai", r.Period.ToDate},
		{"Cakupan", scope, "Skor Kesehatan", fmt.Sprintf("%.1f (Grade %s - %s)", r.Health.Score, r.Health.Grade, r.Health.Label)},
		{},
		{"RINGKASAN UTAMA", "NILAI"},
		{"Uptime Perangkat (%)", formatOptFloat(r.Internet.DeviceUptimePct, 2)},
		{"Latency Rata-rata (ms)", formatOptFloat(r.Internet.AvgLatencyMs, 2)},
		{"Latency Puncak (ms)", formatOptFloat(r.Internet.MaxLatencyMs, 2)},
		{"Packet Loss Rata-rata (%)", formatOptFloat(r.Internet.AvgPacketLoss, 2)},
		{"PPPoE Aktif Rata-rata / Puncak", fmt.Sprintf("%.1f / %d", r.Subscribers.AvgPPPoE, r.Subscribers.MaxPPPoE)},
		{"Hotspot Aktif Rata-rata / Puncak", fmt.Sprintf("%.1f / %d", r.Subscribers.AvgHotspot, r.Subscribers.MaxHotspot)},
		{"ONU Online / Total / Redaman Lemah", fmt.Sprintf("%d / %d / %d", r.Subscribers.ONUOnline, r.Subscribers.ONUTotal, r.Subscribers.ONUWeakSignal)},
		{"Total Insiden Putus / Pulih", fmt.Sprintf("%d / %d", r.Stability.OfflineEvents, r.Stability.OnlineEvents)},
		{"Subjek Flapping / Intermittent", fmt.Sprintf("%d / %d", r.Stability.FlappingSubjects, r.Stability.IntermittentSubjects)},
		{"Trafik Download Rata-rata / Puncak (bps)", fmt.Sprintf("%d / %d", r.Traffic.AvgRxBps, r.Traffic.MaxRxBps)},
		{"Trafik Upload Rata-rata / Puncak (bps)", fmt.Sprintf("%d / %d", r.Traffic.AvgTxBps, r.Traffic.MaxTxBps)},
		{"Sumber Trafik Uplink", r.Traffic.SourceLabel},
		{"Tugas NOC Selesai / Dibuat / Aktif / Lewat Tenggat", fmt.Sprintf("%d / %d / %d / %d", r.Tasks.CompletedInPeriod, r.Tasks.CreatedInPeriod, r.Tasks.ActiveNow, r.Tasks.OverdueNow)},
		{},
		{"TREN PERIODE", "Uptime (%)", "Latency (ms)", "Packet Loss (%)", "Avg PPPoE", "Max PPPoE", "Avg Hotspot", "Max Hotspot", "Insiden", "Avg Rx (bps)", "Avg Tx (bps)"},
	}

	for _, b := range r.Series {
		rows = append(rows, []string{
			b.Bucket,
			formatOptFloat(b.UptimePct, 2),
			formatOptFloat(b.AvgLatencyMs, 2),
			formatOptFloat(b.AvgPacketLoss, 2),
			fmt.Sprintf("%.1f", b.AvgPPPoE),
			strconv.Itoa(b.MaxPPPoE),
			fmt.Sprintf("%.1f", b.AvgHotspot),
			strconv.Itoa(b.MaxHotspot),
			strconv.Itoa(b.Incidents),
			strconv.FormatUint(b.AvgRxBps, 10),
			strconv.FormatUint(b.AvgTxBps, 10),
		})
	}

	if len(r.DeviceDowntimes) > 0 {
		rows = append(rows,
			[]string{},
			[]string{"REKAP DOWNTIME PER PERANGKAT", "Tipe", "IP Address", "Status", "Uptime (%)", "Jumlah Down", "Durasi Off (detik)", "Durasi Off"},
		)
		for _, d := range r.DeviceDowntimes {
			rows = append(rows, []string{
				d.DeviceName,
				strings.ToUpper(d.DeviceType),
				d.IPAddress,
				d.CurrentStatus,
				formatOptFloat(d.UptimePct, 2),
				strconv.Itoa(d.DownCount),
				strconv.FormatUint(d.DowntimeSeconds, 10),
				formatDurationShort(d.DowntimeSeconds),
			})
		}
	}

	rows = append(rows,
		[]string{},
		[]string{"TOP SUBJEK PALING SERING BERMASALAH", "Perangkat", "MAC Address", "Kategori", "Tingkat", "Transisi", "Putus", "Pulih"},
	)
	for _, s := range r.Stability.TopUnstable {
		rows = append(rows, []string{
			s.SubjectName,
			s.DeviceName,
			s.MACAddress,
			strings.ToUpper(s.Category),
			s.Severity,
			strconv.Itoa(s.Transitions),
			strconv.Itoa(s.OfflineCount),
			strconv.Itoa(s.OnlineCount),
		})
	}

	if err := w.WriteAll(rows); err != nil {
		return nil, err
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

// BuildSummaryMessage renders a concise executive NOC report for WA / Telegram.
func BuildSummaryMessage(r Report, brand string, at time.Time) string {
	brand = strings.TrimSpace(brand)
	if brand == "" {
		brand = "RT/RWNet"
	}
	scope := "Semua Perangkat"
	if r.DeviceName != "" {
		scope = r.DeviceName
		if r.InterfaceName != "" {
			scope += " (Interface: " + r.InterfaceName + ")"
		}
	}
	local := at.In(jakarta)
	ts := fmt.Sprintf("%02d %s %d %02d.%02d WIB", local.Day(), shortMonths[local.Month()-1], local.Year(), local.Hour(), local.Minute())

	trafficLine := fmt.Sprintf("📈 Trafik: Avg ↓ %s / ↑ %s · Puncak ↓ %s / ↑ %s",
		formatBpsShort(r.Traffic.AvgRxBps), formatBpsShort(r.Traffic.AvgTxBps),
		formatBpsShort(r.Traffic.MaxRxBps), formatBpsShort(r.Traffic.MaxTxBps),
	)
	if r.Traffic.SourceLabel != "" {
		trafficLine += fmt.Sprintf(" (%s)", r.Traffic.SourceLabel)
	}

	totalDevDown := 0
	var totalDevDownSec uint64
	for _, d := range r.DeviceDowntimes {
		totalDevDown += d.DownCount
		totalDevDownSec += d.DowntimeSeconds
	}
	deviceDownLine := fmt.Sprintf("🔌 Downtime Perangkat: %d× down (total off %s)", totalDevDown, formatDurationShort(totalDevDownSec))

	lines := []string{
		fmt.Sprintf("📊 [%s] Laporan Kualitas Jaringan NOC", brand),
		fmt.Sprintf("📅 Periode: %s", r.Period.Label),
		fmt.Sprintf("🖥️ Cakupan: %s", scope),
		fmt.Sprintf("🏆 Skor Kesehatan: %.1f/100 (Grade %s · %s)", r.Health.Score, r.Health.Grade, r.Health.Label),
		"",
		fmt.Sprintf("🌐 Internet: Uptime %s%% · Latency %s ms (max %s) · Loss %s%%",
			formatOptFloat(r.Internet.DeviceUptimePct, 2),
			formatOptFloat(r.Internet.AvgLatencyMs, 1),
			formatOptFloat(r.Internet.MaxLatencyMs, 1),
			formatOptFloat(r.Internet.AvgPacketLoss, 2),
		),
		deviceDownLine,
		fmt.Sprintf("👥 Pelanggan: PPPoE avg %.0f (max %d) · Hotspot avg %.0f (max %d)",
			r.Subscribers.AvgPPPoE, r.Subscribers.MaxPPPoE, r.Subscribers.AvgHotspot, r.Subscribers.MaxHotspot,
		),
		fmt.Sprintf("📡 ONU OLT: %d/%d online (%.1f%%) · Redaman lemah: %d",
			r.Subscribers.ONUOnline, r.Subscribers.ONUTotal, r.Subscribers.ONUOnlinePct, r.Subscribers.ONUWeakSignal,
		),
		fmt.Sprintf("⚡ Kestabilan: %d putus · rata-rata %.1f flapping/hari & %.1f intermittent/hari",
			r.Stability.OfflineEvents, r.Stability.AvgDailyFlapping, r.Stability.AvgDailyIntermittent,
		),
		trafficLine,
		fmt.Sprintf("✅ Tugas NOC: %d selesai periode ini · %d aktif (%d lewat tenggat)",
			r.Tasks.CompletedInPeriod, r.Tasks.ActiveNow, r.Tasks.OverdueNow,
		),
		fmt.Sprintf("🕒 Dibuat: %s", ts),
	}
	return strings.Join(lines, "\n")
}

func formatOptFloat(v *float64, decimals int) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf("%.*f", decimals, *v)
}

func formatBpsShort(bps uint64) string {
	switch {
	case bps >= 1_000_000_000:
		return fmt.Sprintf("%.2f Gbps", float64(bps)/1_000_000_000)
	case bps >= 1_000_000:
		return fmt.Sprintf("%.2f Mbps", float64(bps)/1_000_000)
	case bps >= 1_000:
		return fmt.Sprintf("%.1f Kbps", float64(bps)/1_000)
	default:
		return fmt.Sprintf("%d bps", bps)
	}
}

func formatDurationShort(totalSeconds uint64) string {
	if totalSeconds == 0 {
		return "0d"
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

func bucketLabel(bucket, groupBy string) string {
	if groupBy == "month" {
		if t, err := time.Parse("2006-01", bucket); err == nil {
			return fmt.Sprintf("%s %d", shortMonths[t.Month()-1], t.Year())
		}
		return bucket
	}
	if t, err := time.Parse("2006-01-02", bucket); err == nil {
		return fmt.Sprintf("%02d %s", t.Day(), shortMonths[t.Month()-1])
	}
	return bucket
}

func sortTopUnstable(items []UnstableSubject, limit int) []UnstableSubject {
	sort.Slice(items, func(i, j int) bool {
		if items[i].PeakDailyTransitions != items[j].PeakDailyTransitions {
			return items[i].PeakDailyTransitions > items[j].PeakDailyTransitions
		}
		if items[i].Transitions != items[j].Transitions {
			return items[i].Transitions > items[j].Transitions
		}
		if items[i].OfflineCount != items[j].OfflineCount {
			return items[i].OfflineCount > items[j].OfflineCount
		}
		return items[i].LastEventAt.After(items[j].LastEventAt)
	})
	if len(items) > limit {
		return items[:limit]
	}
	return items
}

// IsReportableInterfaceName returns true for physical router/switch/OLT ports
// as well as VLAN and Bridge interfaces, while excluding PPPoE subscriber
// sessions, VPN tunnels, loopbacks, and container virtual interfaces.
func IsReportableInterfaceName(name string) bool {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		return false
	}
	excludedPrefixes := []string{
		"<pppoe-", "pppoe-", "ovpn", "l2tp", "pptp",
		"sstp", "wg", "wireguard", "eoip", "gre", "ipip", "lo", "loopback",
		"bond", "vrrp", "docker", "veth",
	}
	for _, p := range excludedPrefixes {
		if strings.HasPrefix(s, p) {
			return false
		}
	}
	if strings.Contains(s, "vpn") {
		return false
	}
	allowedPrefixes := []string{
		"ether", "sfp", "qsfp", "combo", "ge", "xge", "gpon", "epon",
		"pon", "eth", "wlan", "wifi", "gigabit", "fastethernet", "tengig", "port",
		"vlan", "bridge",
	}
	for _, p := range allowedPrefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// NaturalSortStrings sorts interface names so ether2 precedes ether10.
func NaturalSortStrings(items []string) {
	sort.Slice(items, func(i, j int) bool {
		return naturalLess(items[i], items[j])
	})
}

func naturalLess(a, b string) bool {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	ia, ib := 0, 0
	for ia < len(la) && ib < len(lb) {
		ca, cb := la[ia], lb[ib]
		if ca >= '0' && ca <= '9' && cb >= '0' && cb <= '9' {
			ja := ia
			for ja < len(la) && la[ja] >= '0' && la[ja] <= '9' {
				ja++
			}
			jb := ib
			for jb < len(lb) && lb[jb] >= '0' && lb[jb] <= '9' {
				jb++
			}
			na, _ := strconv.Atoi(la[ia:ja])
			nb, _ := strconv.Atoi(lb[ib:jb])
			if na != nb {
				return na < nb
			}
			ia, ib = ja, jb
			continue
		}
		if ca != cb {
			return ca < cb
		}
		ia++
		ib++
	}
	return len(la) < len(lb)
}

// PickAutoUplinkInterface chooses a single primary uplink interface for a
// device when no explicit uplink_interface has been configured, avoiding
// multi-port or cross-device traffic double-counting.
func PickAutoUplinkInterface(candidates []UplinkCandidate) string {
	bestFor := func(match func(UplinkCandidate) bool) string {
		var bestName string
		var bestPeak uint64
		var bestAvg uint64
		for _, c := range candidates {
			peak := c.MaxRxBps + c.MaxTxBps
			avg := c.AvgRxBps + c.AvgTxBps
			if peak == 0 && avg == 0 {
				continue
			}
			if !match(c) {
				continue
			}
			if bestName == "" || peak > bestPeak || (peak == bestPeak && avg > bestAvg) {
				bestName = c.Name
				bestPeak = peak
				bestAvg = avg
			}
		}
		return bestName
	}

	uplinkHints := []string{
		"isp", "wan", "uplink", "metro", "indihome", "astinet", "biznet",
		"icon", "pmy", "gateway", "transit", "sfp", "xge", "ge ", "ge0", "ge1",
	}
	downlinkHints := []string{"distribusi", "hotspot", "pppoe", "mgmt", "-lan", "_lan", " lan", "epon", "gpon"}

	isBridge := func(name string) bool {
		return strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), "bridge")
	}
	isUplinkNamed := func(c UplinkCandidate) bool {
		low := strings.ToLower(strings.TrimSpace(c.Name))
		if isBridge(low) {
			return false
		}
		for _, d := range downlinkHints {
			if strings.Contains(low, d) {
				return false
			}
		}
		for _, h := range uplinkHints {
			if strings.Contains(low, h) {
				return true
			}
		}
		return false
	}

	if picked := bestFor(isUplinkNamed); picked != "" {
		return picked
	}
	if picked := bestFor(func(c UplinkCandidate) bool { return !isBridge(c.Name) }); picked != "" {
		return picked
	}
	return bestFor(func(UplinkCandidate) bool { return true })
}
