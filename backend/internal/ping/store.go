package ping

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Store is the persistence boundary for RouterOS ping results.
type Store interface {
	Record(ctx context.Context, input RecordInput) (Check, error)
	LatestAll(ctx context.Context) ([]Check, error)
	History(ctx context.Context, deviceID int64, filter HistoryFilter) ([]Check, error)
	PruneBefore(ctx context.Context, cutoff time.Time) (int64, error)
}

type MySQLStore struct {
	db *sql.DB
}

func NewMySQLStore(db *sql.DB) *MySQLStore {
	return &MySQLStore{db: db}
}

const checkColumns = `id, device_id, device_name, target_key, target_name, target_host,
	recorded_at, sent, received, reachable, packet_loss,
	avg_latency_ms, max_latency_ms, message, created_at`

const selectColumns = `p.id, p.device_id, d.name AS device_name, p.target_key, p.target_name, p.target_host,
	p.recorded_at, p.sent, p.received, p.reachable, p.packet_loss,
	p.avg_latency_ms, p.max_latency_ms, COALESCE(p.message, '') AS message, p.created_at`

const joinClause = ` FROM ping_checks p
	INNER JOIN rtrwnet_devices d ON d.id = p.device_id`

func (s *MySQLStore) Record(ctx context.Context, input RecordInput) (Check, error) {
	recordedAt := input.RecordedAt.UTC()
	if recordedAt.IsZero() {
		recordedAt = time.Now().UTC()
	}

	result, err := s.db.ExecContext(ctx,
		`INSERT INTO ping_checks (
			device_id, target_key, target_name, target_host, recorded_at,
			sent, received, reachable, packet_loss, avg_latency_ms, max_latency_ms, message
		 ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		input.DeviceID, input.Target.Key, input.Target.Name, input.Target.Host, recordedAt,
		input.Sent, input.Received, input.Received > 0, input.resultPacketLoss(),
		nullFloat64Ptr(input.AvgLatencyMS), nullFloat64Ptr(input.MaxLatencyMS),
		nullString(input.Message),
	)
	if err != nil {
		return Check{}, fmt.Errorf("record ping check for device %d: %w", input.DeviceID, err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return Check{}, fmt.Errorf("read inserted ping check id: %w", err)
	}

	row := s.db.QueryRowContext(ctx,
		`SELECT `+selectColumns+joinClause+` WHERE p.id = ?`, id,
	)
	item, err := scanCheck(row)
	if err != nil {
		return Check{}, fmt.Errorf("read inserted ping check %d: %w", id, err)
	}
	return item, nil
}

func (r RecordInput) resultPacketLoss() float64 {
	return ProbeResult{Sent: r.Sent, Received: r.Received}.PacketLoss()
}

func (s *MySQLStore) LatestAll(ctx context.Context) ([]Check, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+selectColumns+joinClause+`
		 INNER JOIN (
		     SELECT device_id, target_key, MAX(id) AS latest_id
		     FROM ping_checks
		     GROUP BY device_id, target_key
		 ) latest ON p.id = latest.latest_id
		 ORDER BY d.name ASC, p.target_key ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list latest ping checks: %w", err)
	}
	defer rows.Close()

	return scanChecks(rows)
}

func (s *MySQLStore) History(ctx context.Context, deviceID int64, filter HistoryFilter) ([]Check, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = DefaultHistoryLimit
	}
	if limit > MaxHistoryLimit {
		limit = MaxHistoryLimit
	}

	conditions := []string{`p.device_id = ?`}
	args := []any{deviceID}
	if filter.From != nil {
		conditions = append(conditions, `p.recorded_at >= ?`)
		args = append(args, filter.From.UTC())
	}
	if filter.To != nil {
		conditions = append(conditions, `p.recorded_at <= ?`)
		args = append(args, filter.To.UTC())
	}
	args = append(args, limit)

	query := `SELECT ` + checkColumns + ` FROM (
		SELECT ` + selectColumns + `
		FROM ping_checks p
		INNER JOIN rtrwnet_devices d ON d.id = p.device_id
		WHERE ` + strings.Join(conditions, ` AND `) + `
		ORDER BY p.recorded_at DESC, p.id DESC
		LIMIT ?
	) recent ORDER BY recorded_at ASC, id ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query ping history for device %d: %w", deviceID, err)
	}
	defer rows.Close()

	return scanChecks(rows)
}

const pingPruneChunkSize = 5000

func (s *MySQLStore) PruneBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	cutoffUTC := cutoff.UTC()
	var total int64
	for {
		if ctx.Err() != nil {
			return total, ctx.Err()
		}
		result, err := s.db.ExecContext(ctx,
			`DELETE FROM ping_checks WHERE recorded_at < ? LIMIT ?`,
			cutoffUTC, pingPruneChunkSize,
		)
		if err != nil {
			return total, fmt.Errorf("prune ping checks before %s: %w", cutoffUTC.Format(time.RFC3339), err)
		}

		deleted, err := result.RowsAffected()
		if err != nil {
			return total, fmt.Errorf("read pruned ping check count: %w", err)
		}
		total += deleted
		if deleted < pingPruneChunkSize {
			break
		}
	}
	return total, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanChecks(rows *sql.Rows) ([]Check, error) {
	items := make([]Check, 0)
	for rows.Next() {
		item, err := scanCheck(rows)
		if err != nil {
			return nil, fmt.Errorf("scan ping check: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ping checks: %w", err)
	}
	return items, nil
}

func scanCheck(s scanner) (Check, error) {
	var (
		item    Check
		avg     sql.NullFloat64
		max     sql.NullFloat64
		message sql.NullString
	)

	err := s.Scan(
		&item.ID,
		&item.DeviceID,
		&item.DeviceName,
		&item.TargetKey,
		&item.TargetName,
		&item.TargetHost,
		&item.RecordedAt,
		&item.Sent,
		&item.Received,
		&item.Reachable,
		&item.PacketLoss,
		&avg,
		&max,
		&message,
		&item.CreatedAt,
	)
	if err != nil {
		return Check{}, err
	}

	if avg.Valid {
		value := avg.Float64
		item.AvgLatencyMS = &value
	}
	if max.Valid {
		value := max.Float64
		item.MaxLatencyMS = &value
	}
	if message.Valid {
		item.Message = message.String
	}
	return item, nil
}

func nullFloat64Ptr(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullString(v string) any {
	if v == "" {
		return nil
	}
	return v
}
