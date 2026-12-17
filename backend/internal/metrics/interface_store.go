package metrics

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// InterfaceInfo is a discovered interface with its most recent rates. It is
// used to populate the interface selectors on the dashboard and device page.
type InterfaceInfo struct {
	DeviceID    int64   `json:"deviceId"`
	DeviceName  string  `json:"deviceName"`
	Name        string  `json:"name"`
	LatestRxBps *uint64 `json:"latestRxBps"`
	LatestTxBps *uint64 `json:"latestTxBps"`
}

// InterfaceRecordInput is one per-interface counter sample from a poll.
type InterfaceRecordInput struct {
	DeviceID   int64
	Name       string
	RecordedAt time.Time
	InOctets   *uint64
	OutOctets  *uint64
	RxBps      *uint64
	TxBps      *uint64
	Status     string
	CallerID   string
}

// InterfaceState is the latest operational state of a single interface.
type InterfaceState struct {
	DeviceID   int64
	DeviceName string
	Name       string
	Status     string
	CallerID   string
	RecordedAt time.Time
}

// InterfaceStore persists and queries per-device, per-interface throughput.
type InterfaceStore interface {
	RecordBatch(ctx context.Context, inputs []InterfaceRecordInput) error
	List(ctx context.Context, deviceID int64) ([]InterfaceInfo, error)
	LatestStatuses(ctx context.Context) ([]InterfaceState, error)
	Traffic(ctx context.Context, deviceID int64, name string, filter HistoryFilter) ([]TrafficPoint, error)
	PruneBefore(ctx context.Context, cutoff time.Time) (int64, error)
}

type MySQLInterfaceStore struct {
	db *sql.DB
}

func NewMySQLInterfaceStore(db *sql.DB) *MySQLInterfaceStore {
	return &MySQLInterfaceStore{db: db}
}

func (s *MySQLInterfaceStore) RecordBatch(ctx context.Context, inputs []InterfaceRecordInput) error {
	if len(inputs) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin interface metrics batch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	statement, err := tx.PrepareContext(ctx,
		`INSERT INTO network_interface_metrics (
			device_id, interface_name, recorded_at,
			in_octets, out_octets, rx_bps, tx_bps, oper_status, caller_id
		 ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
	)
	if err != nil {
		return fmt.Errorf("prepare interface metrics insert: %w", err)
	}
	defer statement.Close()

	for _, input := range inputs {
		recordedAt := input.RecordedAt.UTC()
		if recordedAt.IsZero() {
			recordedAt = time.Now().UTC()
		}
		if _, err := statement.ExecContext(ctx,
			input.DeviceID, input.Name, recordedAt,
			nullUint64Ptr(input.InOctets), nullUint64Ptr(input.OutOctets),
			nullUint64Ptr(input.RxBps), nullUint64Ptr(input.TxBps),
			nullOperStatus(input.Status), strings.TrimSpace(input.CallerID),
		); err != nil {
			return fmt.Errorf("record interface %s for device %d: %w", input.Name, input.DeviceID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit interface metrics batch: %w", err)
	}
	return nil
}

func (s *MySQLInterfaceStore) List(ctx context.Context, deviceID int64) ([]InterfaceInfo, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT m.device_id, d.name, m.interface_name, m.rx_bps, m.tx_bps
		 FROM network_interface_metrics m
		 INNER JOIN rtrwnet_devices d ON d.id = m.device_id
		 INNER JOIN (
		     SELECT device_id, interface_name, MAX(id) AS latest_id
		     FROM network_interface_metrics
		     WHERE ? = 0 OR device_id = ?
		     GROUP BY device_id, interface_name
		 ) latest ON m.id = latest.latest_id
		 ORDER BY d.name ASC, m.interface_name ASC`,
		deviceID, deviceID,
	)
	if err != nil {
		return nil, fmt.Errorf("list interfaces: %w", err)
	}
	defer rows.Close()

	items := make([]InterfaceInfo, 0)
	for rows.Next() {
		var (
			item  InterfaceInfo
			rxBps nullUint64
			txBps nullUint64
		)
		if err := rows.Scan(&item.DeviceID, &item.DeviceName, &item.Name, &rxBps, &txBps); err != nil {
			return nil, fmt.Errorf("scan interface info: %w", err)
		}
		item.LatestRxBps = rxBps.Ptr()
		item.LatestTxBps = txBps.Ptr()
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate interfaces: %w", err)
	}
	return items, nil
}

// Traffic returns per-device throughput. An empty name sums every interface,
// which matches the aggregate rate stored in network_metrics.
func (s *MySQLInterfaceStore) Traffic(ctx context.Context, deviceID int64, name string, filter HistoryFilter) ([]TrafficPoint, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = DefaultHistoryLimit
	}
	if limit > MaxHistoryLimit {
		limit = MaxHistoryLimit
	}

	conditions := []string{`device_id = ?`}
	args := []any{deviceID}
	if strings.TrimSpace(name) != "" {
		conditions = append(conditions, `interface_name = ?`)
		args = append(args, name)
	}
	if filter.From != nil {
		conditions = append(conditions, `recorded_at >= ?`)
		args = append(args, filter.From.UTC())
	}
	if filter.To != nil {
		conditions = append(conditions, `recorded_at <= ?`)
		args = append(args, filter.To.UTC())
	}
	args = append(args, limit)

	query := `SELECT recorded_at, rx_bps, tx_bps FROM (
		SELECT recorded_at,
		       COALESCE(SUM(rx_bps), 0) AS rx_bps,
		       COALESCE(SUM(tx_bps), 0) AS tx_bps
		FROM network_interface_metrics
		WHERE ` + strings.Join(conditions, ` AND `) + `
		GROUP BY recorded_at
		ORDER BY recorded_at DESC
		LIMIT ?
	) recent ORDER BY recorded_at ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query interface traffic for device %d: %w", deviceID, err)
	}
	defer rows.Close()

	points := make([]TrafficPoint, 0)
	for rows.Next() {
		var point TrafficPoint
		if err := rows.Scan(&point.RecordedAt, &point.RxBps, &point.TxBps); err != nil {
			return nil, fmt.Errorf("scan interface traffic point: %w", err)
		}
		points = append(points, point)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate interface traffic points: %w", err)
	}
	return points, nil
}

// LatestStatuses returns the most recent operational state per interface. It
// feeds the alert engine, which detects online/offline transitions over time.
func (s *MySQLInterfaceStore) LatestStatuses(ctx context.Context) ([]InterfaceState, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT m.device_id, d.name, m.interface_name, COALESCE(m.oper_status, ''), COALESCE(m.caller_id, ''), m.recorded_at
		 FROM network_interface_metrics m
		 INNER JOIN rtrwnet_devices d ON d.id = m.device_id
		 INNER JOIN (
		     SELECT device_id, interface_name, MAX(id) AS latest_id
		     FROM network_interface_metrics
		     GROUP BY device_id, interface_name
		 ) latest ON m.id = latest.latest_id
		 WHERE m.oper_status IS NOT NULL
		 ORDER BY d.name ASC, m.interface_name ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list latest interface statuses: %w", err)
	}
	defer rows.Close()

	items := make([]InterfaceState, 0)
	for rows.Next() {
		var item InterfaceState
		if err := rows.Scan(&item.DeviceID, &item.DeviceName, &item.Name, &item.Status, &item.CallerID, &item.RecordedAt); err != nil {
			return nil, fmt.Errorf("scan interface status: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate interface statuses: %w", err)
	}
	return items, nil
}

func nullOperStatus(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func (s *MySQLInterfaceStore) PruneBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	result, err := s.db.ExecContext(ctx,
		`DELETE FROM network_interface_metrics WHERE recorded_at < ?`, cutoff.UTC(),
	)
	if err != nil {
		return 0, fmt.Errorf("prune interface metrics before %s: %w", cutoff.UTC().Format(time.RFC3339), err)
	}

	deleted, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("read pruned interface metric count: %w", err)
	}
	return deleted, nil
}
