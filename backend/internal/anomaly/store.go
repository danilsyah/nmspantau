package anomaly

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Store computes anomaly reports from recorded telemetry and alerts.
type Store interface {
	Report(ctx context.Context, filter Filter) (Report, error)
}

type MySQLStore struct {
	db *sql.DB
}

func NewMySQLStore(db *sql.DB) *MySQLStore {
	return &MySQLStore{db: db}
}

func (s *MySQLStore) Report(ctx context.Context, filter Filter) (Report, error) {
	window := filter.Window
	if !window.Valid() {
		window = Window24h
	}
	now := time.Now().UTC()
	cutoff := now.Add(-window.Duration())

	events, err := s.listWindowEvents(ctx, cutoff, filter.DeviceID)
	if err != nil {
		return Report{}, err
	}

	onuMeta, err := s.loadONUMeta(ctx, filter.DeviceID)
	if err != nil {
		return Report{}, err
	}

	ifaceMeta, err := s.loadInterfaceMeta(ctx, filter.DeviceID)
	if err != nil {
		return Report{}, err
	}

	return Aggregate(events, onuMeta, ifaceMeta, filter, now), nil
}

func (s *MySQLStore) listWindowEvents(ctx context.Context, cutoff time.Time, deviceID int64) ([]RawEvent, error) {
	conditions := []string{
		`a.subject_type IN ('onu', 'interface')`,
		`a.status IN ('online', 'offline')`,
		`a.created_at >= ?`,
	}
	args := []any{cutoff.UTC()}
	if deviceID > 0 {
		conditions = append(conditions, `a.device_id = ?`)
		args = append(args, deviceID)
	}

	query := `SELECT a.device_id, d.name, a.subject_type, a.subject_key, a.subject_name, a.status, a.created_at
		FROM alerts_log a
		INNER JOIN rtrwnet_devices d ON d.id = a.device_id
		WHERE ` + strings.Join(conditions, ` AND `) + `
		ORDER BY a.created_at ASC, a.id ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list anomaly window events: %w", err)
	}
	defer rows.Close()

	events := make([]RawEvent, 0)
	for rows.Next() {
		var ev RawEvent
		if err := rows.Scan(
			&ev.DeviceID, &ev.DeviceName, &ev.SubjectType, &ev.SubjectKey,
			&ev.SubjectName, &ev.Status, &ev.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan anomaly event: %w", err)
		}
		events = append(events, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate anomaly events: %w", err)
	}
	return events, nil
}

func (s *MySQLStore) loadONUMeta(ctx context.Context, deviceID int64) (map[subjectID]ONUMeta, error) {
	query := `SELECT device_id, onu_key, pon_port, onu_number, mac_address, alias, olt_name, status, rx_power_dbm, tx_power_dbm
		FROM olt_onus`
	var args []any
	if deviceID > 0 {
		query += ` WHERE device_id = ?`
		args = append(args, deviceID)
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list onu metadata for anomalies: %w", err)
	}
	defer rows.Close()

	meta := make(map[subjectID]ONUMeta)
	for rows.Next() {
		var (
			devID     int64
			onuKey    string
			ponPort   string
			onuNumber uint32
			mac       string
			alias     string
			oltName   string
			status    string
			rx        sql.NullFloat64
			tx        sql.NullFloat64
		)
		if err := rows.Scan(&devID, &onuKey, &ponPort, &onuNumber, &mac, &alias, &oltName, &status, &rx, &tx); err != nil {
			return nil, fmt.Errorf("scan onu metadata: %w", err)
		}
		entry := ONUMeta{
			DisplayName: resolveONUName(alias, oltName, ponPort, onuNumber),
			MACAddress:  strings.TrimSpace(mac),
			PONPort:     strings.TrimSpace(ponPort),
			Status:      strings.TrimSpace(status),
		}
		if rx.Valid {
			v := rx.Float64
			entry.RxPowerDBm = &v
		}
		if tx.Valid {
			v := tx.Float64
			entry.TxPowerDBm = &v
		}
		meta[subjectID{deviceID: devID, subjectType: "onu", subjectKey: onuKey}] = entry
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate onu metadata: %w", err)
	}
	return meta, nil
}

func (s *MySQLStore) loadInterfaceMeta(ctx context.Context, deviceID int64) (map[subjectID]InterfaceMeta, error) {
	// Fetch latest status and caller_id per (device_id, interface_name).
	query := `SELECT m.device_id, m.interface_name, COALESCE(m.oper_status, ''), COALESCE(m.caller_id, '')
		FROM network_interface_metrics m
		INNER JOIN (
			SELECT device_id, interface_name, MAX(id) AS latest_id
			FROM network_interface_metrics
			WHERE ? = 0 OR device_id = ?
			GROUP BY device_id, interface_name
		) latest ON m.id = latest.latest_id`

	rows, err := s.db.QueryContext(ctx, query, deviceID, deviceID)
	if err != nil {
		return nil, fmt.Errorf("list interface metadata for anomalies: %w", err)
	}
	defer rows.Close()

	meta := make(map[subjectID]InterfaceMeta)
	for rows.Next() {
		var (
			devID    int64
			ifName   string
			oper     string
			callerID string
		)
		if err := rows.Scan(&devID, &ifName, &oper, &callerID); err != nil {
			return nil, fmt.Errorf("scan interface metadata: %w", err)
		}
		status := ""
		switch strings.ToLower(strings.TrimSpace(oper)) {
		case "up":
			status = "online"
		case "down":
			status = "offline"
		}
		meta[subjectID{deviceID: devID, subjectType: "interface", subjectKey: ifName}] = InterfaceMeta{
			Status:   status,
			CallerID: strings.TrimSpace(callerID),
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate interface metadata: %w", err)
	}
	return meta, nil
}

func resolveONUName(alias, oltName, ponPort string, onuNumber uint32) string {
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
