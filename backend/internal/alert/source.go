package alert

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"nmsjaringanku/backend/internal/metrics"
)

// DeviceState is the current operational status and downtime metadata of a
// monitored network device (router, switch, OLT, or ONU).
type DeviceState struct {
	DeviceID        int64
	DeviceName      string
	DeviceType      string
	IPAddress       string
	Status          string
	StatusChangedAt *time.Time
	LastOfflineAt   *time.Time
	LastDowntimeSec *uint64
}

// ONUState is the current status of one OLT ONU as stored by the collector.
type ONUState struct {
	DeviceID   int64
	DeviceName string
	Key        string
	Name       string
	MACAddress string
	Status     string
	RxPowerDBm *float64
	TxPowerDBm *float64
}

// Source reads the current state of devices, ONUs, and interfaces.
type Source interface {
	CurrentDevices(ctx context.Context) ([]DeviceState, error)
	CurrentONUs(ctx context.Context) ([]ONUState, error)
	CurrentInterfaces(ctx context.Context) ([]metrics.InterfaceState, error)
}

type MySQLSource struct {
	db *sql.DB
}

func NewMySQLSource(db *sql.DB) *MySQLSource {
	return &MySQLSource{db: db}
}

func (s *MySQLSource) CurrentDevices(ctx context.Context) ([]DeviceState, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, device_type, ip_address, status,
		        status_changed_at, last_offline_at, last_downtime_sec
		 FROM rtrwnet_devices
		 ORDER BY id ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list device states: %w", err)
	}
	defer rows.Close()

	items := make([]DeviceState, 0)
	for rows.Next() {
		var (
			item            DeviceState
			statusChangedAt sql.NullTime
			lastOfflineAt   sql.NullTime
			lastDowntimeSec sql.NullInt64
		)
		if err := rows.Scan(
			&item.DeviceID, &item.DeviceName, &item.DeviceType, &item.IPAddress,
			&item.Status, &statusChangedAt, &lastOfflineAt, &lastDowntimeSec,
		); err != nil {
			return nil, fmt.Errorf("scan device state: %w", err)
		}
		if statusChangedAt.Valid {
			t := statusChangedAt.Time.UTC()
			item.StatusChangedAt = &t
		}
		if lastOfflineAt.Valid {
			t := lastOfflineAt.Time.UTC()
			item.LastOfflineAt = &t
		}
		if lastDowntimeSec.Valid && lastDowntimeSec.Int64 >= 0 {
			v := uint64(lastDowntimeSec.Int64)
			item.LastDowntimeSec = &v
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate device states: %w", err)
	}
	return items, nil
}

func (s *MySQLSource) CurrentONUs(ctx context.Context) ([]ONUState, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT o.device_id, d.name, o.onu_key, o.pon_port, o.onu_number, o.mac_address, o.alias, o.olt_name, o.status,
		        o.rx_power_dbm, o.tx_power_dbm
		 FROM olt_onus o
		 INNER JOIN rtrwnet_devices d ON d.id = o.device_id
		 WHERE o.archived_at IS NULL`,
	)
	if err != nil {
		return nil, fmt.Errorf("list onu states: %w", err)
	}
	defer rows.Close()

	items := make([]ONUState, 0)
	for rows.Next() {
		var (
			item      ONUState
			ponPort   string
			onuNumber uint32
			alias     string
			oltName   string
			rxPower   sql.NullFloat64
			txPower   sql.NullFloat64
		)
		if err := rows.Scan(
			&item.DeviceID, &item.DeviceName, &item.Key, &ponPort, &onuNumber,
			&item.MACAddress, &alias, &oltName, &item.Status, &rxPower, &txPower,
		); err != nil {
			return nil, fmt.Errorf("scan onu state: %w", err)
		}
		item.MACAddress = strings.TrimSpace(item.MACAddress)
		item.Name = onuDisplayName(alias, oltName, ponPort, onuNumber)
		if rxPower.Valid {
			v := rxPower.Float64
			item.RxPowerDBm = &v
		}
		if txPower.Valid {
			v := txPower.Float64
			item.TxPowerDBm = &v
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate onu states: %w", err)
	}
	return items, nil
}

func (s *MySQLSource) CurrentInterfaces(ctx context.Context) ([]metrics.InterfaceState, error) {
	return metrics.NewMySQLInterfaceStore(s.db).LatestStatuses(ctx)
}

func onuDisplayName(alias, oltName, ponPort string, onuNumber uint32) string {
	for _, name := range []string{alias, oltName} {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			return trimmed
		}
	}
	if ponPort != "" && onuNumber > 0 {
		return fmt.Sprintf("%s · ONU #%s", ponPort, strconv.FormatUint(uint64(onuNumber), 10))
	}
	return "ONU"
}

func interfaceStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "up":
		return string(StatusOnline)
	case "down":
		return string(StatusOffline)
	default:
		return ""
	}
}
