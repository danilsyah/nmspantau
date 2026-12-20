package metrics

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Store is the persistence boundary for collected device metrics.
type Store interface {
	Record(ctx context.Context, input RecordInput) (Metric, error)
	LatestByDevice(ctx context.Context, deviceID int64) (*Metric, error)
	LatestAll(ctx context.Context) ([]Metric, error)
	History(ctx context.Context, deviceID int64, filter HistoryFilter) ([]Metric, error)
	Traffic(ctx context.Context, filter HistoryFilter) ([]TrafficPoint, error)
	PruneBefore(ctx context.Context, cutoff time.Time) (int64, error)
}

type MySQLStore struct {
	db *sql.DB
}

func NewMySQLStore(db *sql.DB) *MySQLStore {
	return &MySQLStore{db: db}
}

const selectColumns = `id, device_id, recorded_at, reachable, latency_ms,
	cpu_usage, mem_usage, if_in_octets, if_out_octets, rx_bps, tx_bps,
	packet_loss, created_at`

func (s *MySQLStore) Record(ctx context.Context, input RecordInput) (Metric, error) {
	recordedAt := input.RecordedAt.UTC()
	if recordedAt.IsZero() {
		recordedAt = time.Now().UTC()
	}

	result, err := s.db.ExecContext(ctx,
		`INSERT INTO network_metrics (
			device_id, recorded_at, reachable, latency_ms,
			cpu_usage, mem_usage, if_in_octets, if_out_octets,
			rx_bps, tx_bps, packet_loss
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		input.DeviceID, recordedAt, input.Reachable, nullInt64Ptr(input.LatencyMS),
		nullFloat64Ptr(input.CPUUsage), nullFloat64Ptr(input.MemUsage),
		nullUint64Ptr(input.IfInOctets), nullUint64Ptr(input.IfOutOctets),
		nullUint64Ptr(input.RxBps), nullUint64Ptr(input.TxBps),
		nullFloat64Ptr(input.PacketLoss),
	)
	if err != nil {
		return Metric{}, fmt.Errorf("record metric for device %d: %w", input.DeviceID, err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return Metric{}, fmt.Errorf("read inserted metric id: %w", err)
	}

	row := s.db.QueryRowContext(ctx,
		`SELECT `+selectColumns+` FROM network_metrics WHERE id = ?`,
		id,
	)
	item, err := scanMetric(row)
	if err != nil {
		return Metric{}, fmt.Errorf("read inserted metric %d: %w", id, err)
	}
	return item, nil
}

func (s *MySQLStore) LatestByDevice(ctx context.Context, deviceID int64) (*Metric, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+selectColumns+`
		 FROM network_metrics
		 WHERE device_id = ?
		 ORDER BY recorded_at DESC, id DESC
		 LIMIT 1`,
		deviceID,
	)

	item, err := scanMetric(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("latest metric for device %d: %w", deviceID, err)
	}
	return &item, nil
}

func (s *MySQLStore) LatestAll(ctx context.Context) ([]Metric, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT m.id, m.device_id, m.recorded_at, m.reachable, m.latency_ms,
		        m.cpu_usage, m.mem_usage, m.if_in_octets, m.if_out_octets,
		        m.rx_bps, m.tx_bps, m.packet_loss, m.created_at
		 FROM network_metrics m
		 INNER JOIN (
		     SELECT device_id, MAX(id) AS latest_id
		     FROM network_metrics
		     GROUP BY device_id
		 ) latest ON m.id = latest.latest_id
		 ORDER BY m.device_id ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list latest metrics: %w", err)
	}
	defer rows.Close()

	return scanMetrics(rows)
}

func (s *MySQLStore) History(ctx context.Context, deviceID int64, filter HistoryFilter) ([]Metric, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = DefaultHistoryLimit
	}
	if limit > MaxHistoryLimit {
		limit = MaxHistoryLimit
	}

	conditions := []string{`device_id = ?`}
	args := []any{deviceID}

	if filter.From != nil {
		conditions = append(conditions, `recorded_at >= ?`)
		args = append(args, filter.From.UTC())
	}
	if filter.To != nil {
		conditions = append(conditions, `recorded_at <= ?`)
		args = append(args, filter.To.UTC())
	}
	args = append(args, limit)

	// Fetch the most recent window in descending order, then reverse to
	// chronological order so charts and tables receive ascending time series.
	query := `SELECT ` + selectColumns + ` FROM (
		SELECT ` + selectColumns + `
		FROM network_metrics
		WHERE ` + strings.Join(conditions, ` AND `) + `
		ORDER BY recorded_at DESC, id DESC
		LIMIT ?
	) recent ORDER BY recorded_at ASC, id ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query metric history for device %d: %w", deviceID, err)
	}
	defer rows.Close()

	return scanMetrics(rows)
}

// Traffic aggregates per-device throughput into a network-wide time series.
// Each recorded_at bucket sums the rates measured at that instant.
func (s *MySQLStore) Traffic(ctx context.Context, filter HistoryFilter) ([]TrafficPoint, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = DefaultHistoryLimit
	}
	if limit > MaxHistoryLimit {
		limit = MaxHistoryLimit
	}

	conditions := make([]string, 0, 2)
	args := make([]any, 0, 3)
	if filter.From != nil {
		conditions = append(conditions, `recorded_at >= ?`)
		args = append(args, filter.From.UTC())
	}
	if filter.To != nil {
		conditions = append(conditions, `recorded_at <= ?`)
		args = append(args, filter.To.UTC())
	}
	where := ""
	if len(conditions) > 0 {
		where = ` WHERE ` + strings.Join(conditions, ` AND `)
	}
	args = append(args, limit)

	query := `SELECT recorded_at, rx_bps, tx_bps FROM (
		SELECT recorded_at,
		       COALESCE(SUM(rx_bps), 0) AS rx_bps,
		       COALESCE(SUM(tx_bps), 0) AS tx_bps
		FROM network_metrics` + where + `
		GROUP BY recorded_at
		ORDER BY recorded_at DESC
		LIMIT ?
	) recent ORDER BY recorded_at ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query traffic history: %w", err)
	}
	defer rows.Close()

	points := make([]TrafficPoint, 0)
	for rows.Next() {
		var point TrafficPoint
		if err := rows.Scan(&point.RecordedAt, &point.RxBps, &point.TxBps); err != nil {
			return nil, fmt.Errorf("scan traffic point: %w", err)
		}
		points = append(points, point)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate traffic points: %w", err)
	}
	return points, nil
}

func (s *MySQLStore) PruneBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	cutoffUTC := cutoff.UTC()
	var total int64
	for {
		if ctx.Err() != nil {
			return total, ctx.Err()
		}
		result, err := s.db.ExecContext(ctx,
			`DELETE FROM network_metrics WHERE recorded_at < ? LIMIT ?`,
			cutoffUTC, pruneChunkSize,
		)
		if err != nil {
			return total, fmt.Errorf("prune metrics before %s: %w", cutoffUTC.Format(time.RFC3339), err)
		}

		deleted, err := result.RowsAffected()
		if err != nil {
			return total, fmt.Errorf("read pruned metric count: %w", err)
		}
		total += deleted
		if deleted < pruneChunkSize {
			break
		}
	}
	return total, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanMetrics(rows *sql.Rows) ([]Metric, error) {
	items := make([]Metric, 0)
	for rows.Next() {
		item, err := scanMetric(rows)
		if err != nil {
			return nil, fmt.Errorf("scan metric: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate metrics: %w", err)
	}
	return items, nil
}

func scanMetric(s scanner) (Metric, error) {
	var (
		item        Metric
		latencyMS   sql.NullInt64
		cpuUsage    sql.NullFloat64
		memUsage    sql.NullFloat64
		ifInOctets  nullUint64
		ifOutOctets nullUint64
		rxBps       nullUint64
		txBps       nullUint64
		packetLoss  sql.NullFloat64
	)

	err := s.Scan(
		&item.ID,
		&item.DeviceID,
		&item.RecordedAt,
		&item.Reachable,
		&latencyMS,
		&cpuUsage,
		&memUsage,
		&ifInOctets,
		&ifOutOctets,
		&rxBps,
		&txBps,
		&packetLoss,
		&item.CreatedAt,
	)
	if err != nil {
		return Metric{}, err
	}

	item.LatencyMS = ptrFromNullInt64(latencyMS)
	item.CPUUsage = ptrFromNullFloat64(cpuUsage)
	item.MemUsage = ptrFromNullFloat64(memUsage)
	item.IfInOctets = ifInOctets.Ptr()
	item.IfOutOctets = ifOutOctets.Ptr()
	item.RxBps = rxBps.Ptr()
	item.TxBps = txBps.Ptr()
	item.PacketLoss = ptrFromNullFloat64(packetLoss)

	return item, nil
}

type nullUint64 struct {
	Value uint64
	Valid bool
}

func (n *nullUint64) Scan(src any) error {
	if src == nil {
		n.Value = 0
		n.Valid = false
		return nil
	}

	switch value := src.(type) {
	case uint64:
		n.Value = value
		n.Valid = true
		return nil
	case int64:
		if value < 0 {
			return fmt.Errorf("negative uint64 value: %d", value)
		}
		n.Value = uint64(value)
		n.Valid = true
		return nil
	case []byte:
		parsed, err := strconv.ParseUint(string(value), 10, 64)
		if err != nil {
			return err
		}
		n.Value = parsed
		n.Valid = true
		return nil
	case string:
		parsed, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			return err
		}
		n.Value = parsed
		n.Valid = true
		return nil
	default:
		return fmt.Errorf("unsupported uint64 scan type %T", src)
	}
}

func (n nullUint64) Ptr() *uint64 {
	if !n.Valid {
		return nil
	}
	v := n.Value
	return &v
}

func nullInt64Ptr(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullFloat64Ptr(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullUint64Ptr(v *uint64) any {
	if v == nil {
		return nil
	}
	return *v
}

func ptrFromNullInt64(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	v := n.Int64
	return &v
}

func ptrFromNullFloat64(n sql.NullFloat64) *float64 {
	if !n.Valid {
		return nil
	}
	v := n.Float64
	return &v
}
