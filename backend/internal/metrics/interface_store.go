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

const (
	interfaceBatchChunkSize  = 200
	pruneChunkSize           = 5000
	maxPPPoEPruneRowsPerPass = 200000
)

// IsDynamicPPPoEInterface identifies transient Mikrotik PPPoE subscriber
// interfaces (e.g. "<pppoe-user>" or "pppoe-user"). Their latest operational
// state and caller ID are still persisted in network_interface_latest for
// alerts/anomalies, while skipping 30-second historical rows in
// network_interface_metrics keeps table size ~90% smaller on memory-constrained
// servers.
func IsDynamicPPPoEInterface(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	return strings.HasPrefix(low, "<pppoe-") || strings.HasPrefix(low, "pppoe-")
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

	now := time.Now().UTC()

	// Only persist non-PPPoE interfaces into time-series history.
	historyInputs := make([]InterfaceRecordInput, 0, len(inputs))
	for _, item := range inputs {
		if !IsDynamicPPPoEInterface(item.Name) {
			historyInputs = append(historyInputs, item)
		}
	}

	for start := 0; start < len(historyInputs); start += interfaceBatchChunkSize {
		end := min(start+interfaceBatchChunkSize, len(historyInputs))
		if err := execInterfaceChunkInsert(ctx, tx, historyInputs[start:end], now); err != nil {
			return err
		}
	}

	// Keep all interfaces (including dynamic PPPoE) fresh in the latest snapshot table.
	for start := 0; start < len(inputs); start += interfaceBatchChunkSize {
		end := min(start+interfaceBatchChunkSize, len(inputs))
		if err := execInterfaceLatestUpsert(ctx, tx, inputs[start:end], now); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit interface metrics batch: %w", err)
	}
	return nil
}

func execInterfaceChunkInsert(ctx context.Context, tx *sql.Tx, chunk []InterfaceRecordInput, fallbackTime time.Time) error {
	placeholders, args := buildInterfaceBatchArgs(chunk, fallbackTime)
	query := `INSERT INTO network_interface_metrics (
		device_id, interface_name, recorded_at,
		in_octets, out_octets, rx_bps, tx_bps, oper_status, caller_id
	) VALUES ` + placeholders
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("record interface metrics batch (%d rows): %w", len(chunk), err)
	}
	return nil
}

func execInterfaceLatestUpsert(ctx context.Context, tx *sql.Tx, chunk []InterfaceRecordInput, fallbackTime time.Time) error {
	placeholders, args := buildInterfaceBatchArgs(chunk, fallbackTime)
	query := `INSERT INTO network_interface_latest (
		device_id, interface_name, recorded_at,
		in_octets, out_octets, rx_bps, tx_bps, oper_status, caller_id
	) VALUES ` + placeholders + `
	ON DUPLICATE KEY UPDATE
		recorded_at = VALUES(recorded_at),
		in_octets = VALUES(in_octets),
		out_octets = VALUES(out_octets),
		rx_bps = VALUES(rx_bps),
		tx_bps = VALUES(tx_bps),
		oper_status = VALUES(oper_status),
		caller_id = IF(VALUES(caller_id) <> '', VALUES(caller_id), caller_id)`
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("upsert latest interface metrics batch (%d rows): %w", len(chunk), err)
	}
	return nil
}

func buildInterfaceBatchArgs(chunk []InterfaceRecordInput, fallbackTime time.Time) (string, []any) {
	var placeholders strings.Builder
	placeholders.Grow(len(chunk) * 28)
	args := make([]any, 0, len(chunk)*9)

	for i, input := range chunk {
		if i > 0 {
			placeholders.WriteByte(',')
		}
		placeholders.WriteString("(?,?,?,?,?,?,?,?,?)")
		recordedAt := input.RecordedAt.UTC()
		if recordedAt.IsZero() {
			recordedAt = fallbackTime
		}
		args = append(args,
			input.DeviceID, input.Name, recordedAt,
			nullUint64Ptr(input.InOctets), nullUint64Ptr(input.OutOctets),
			nullUint64Ptr(input.RxBps), nullUint64Ptr(input.TxBps),
			nullOperStatus(input.Status), strings.TrimSpace(input.CallerID),
		)
	}
	return placeholders.String(), args
}

func (s *MySQLInterfaceStore) List(ctx context.Context, deviceID int64) ([]InterfaceInfo, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT m.device_id, d.name, m.interface_name, m.rx_bps, m.tx_bps
		 FROM network_interface_latest m
		 INNER JOIN rtrwnet_devices d ON d.id = m.device_id
		 WHERE ? = 0 OR m.device_id = ?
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
		 FROM network_interface_latest m
		 INNER JOIN rtrwnet_devices d ON d.id = m.device_id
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
	cutoffUTC := cutoff.UTC()
	var total int64
	for {
		if ctx.Err() != nil {
			return total, ctx.Err()
		}
		result, err := s.db.ExecContext(ctx,
			`DELETE FROM network_interface_metrics WHERE recorded_at < ? LIMIT ?`,
			cutoffUTC, pruneChunkSize,
		)
		if err != nil {
			return total, fmt.Errorf("prune interface metrics before %s: %w", cutoffUTC.Format(time.RFC3339), err)
		}
		deleted, err := result.RowsAffected()
		if err != nil {
			return total, fmt.Errorf("read pruned interface metric count: %w", err)
		}
		total += deleted
		if deleted < pruneChunkSize {
			break
		}
	}

	// Gradually clean up any legacy dynamic PPPoE time-series rows in small
	// chunks so InnoDB stays responsive on low-RAM hosts.
	var pppoeDeleted int64
	for pppoeDeleted < maxPPPoEPruneRowsPerPass {
		if ctx.Err() != nil {
			return total, ctx.Err()
		}
		result, err := s.db.ExecContext(ctx,
			`DELETE FROM network_interface_metrics
			 WHERE interface_name LIKE '<pppoe-%' OR interface_name LIKE 'pppoe-%'
			 LIMIT ?`,
			pruneChunkSize,
		)
		if err != nil {
			return total, fmt.Errorf("prune legacy pppoe interface metrics: %w", err)
		}
		deleted, err := result.RowsAffected()
		if err != nil {
			return total, fmt.Errorf("read pruned pppoe interface metric count: %w", err)
		}
		total += deleted
		pppoeDeleted += deleted
		if deleted < pruneChunkSize {
			break
		}
	}

	// Also trim stale vanished interfaces (e.g. old dynamic PPPoE sessions) from
	// network_interface_latest once they are older than the retention window.
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM network_interface_latest WHERE recorded_at < ?`,
		cutoffUTC,
	); err != nil {
		return total, fmt.Errorf("prune latest interface snapshots before %s: %w", cutoffUTC.Format(time.RFC3339), err)
	}

	return total, nil
}
