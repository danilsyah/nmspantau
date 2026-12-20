package subscribers

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	sessionBatchChunkSize = 200
	countsPruneChunkSize  = 5000
)

// Store persists and queries active subscriber sessions and count trends.
type Store interface {
	SyncDevice(ctx context.Context, deviceID int64, recordedAt time.Time, sessions []SessionInput) error
	PruneStaleSessions(ctx context.Context, cutoff time.Time) (int64, error)
	PruneCountsBefore(ctx context.Context, cutoff time.Time) (int64, error)
	Snapshot(ctx context.Context, filter Filter) (Snapshot, error)
	Summary(ctx context.Context) (Summary, error)
	EvaluateDropCandidates(ctx context.Context, window time.Duration, freshness time.Duration) ([]DropCandidate, error)
}

type MySQLStore struct {
	db    *sql.DB
	nowFn func() time.Time
}

func NewMySQLStore(db *sql.DB) *MySQLStore {
	return &MySQLStore{
		db:    db,
		nowFn: func() time.Time { return time.Now().UTC() },
	}
}

// SyncDevice atomically replaces the active subscriber snapshot for one router
// and appends a single summary count point to subscriber_counts.
func (s *MySQLStore) SyncDevice(ctx context.Context, deviceID int64, recordedAt time.Time, sessions []SessionInput) error {
	if deviceID <= 0 {
		return nil
	}
	if recordedAt.IsZero() {
		recordedAt = s.nowFn().UTC()
	} else {
		recordedAt = recordedAt.UTC()
	}

	deduped := make([]SessionInput, 0, len(sessions))
	seen := make(map[string]int, len(sessions))
	var pppoeCount, hotspotCount int

	for _, item := range sessions {
		if !item.ServiceType.Valid() {
			continue
		}
		item.Username = truncateStr(strings.TrimSpace(item.Username), 128)
		if item.Username == "" {
			continue
		}
		item.SessionKey = normalizeSessionKey(item)
		item.IPAddress = truncateStr(strings.TrimSpace(item.IPAddress), 64)
		item.CallerID = truncateStr(strings.TrimSpace(item.CallerID), 64)
		if item.StartedAt.IsZero() {
			item.StartedAt = recordedAt.Add(-time.Duration(item.UptimeSeconds) * time.Second)
		} else {
			item.StartedAt = item.StartedAt.UTC()
		}

		dedupKey := string(item.ServiceType) + "|" + item.SessionKey
		if idx, exists := seen[dedupKey]; exists {
			deduped[idx] = item
			continue
		}
		seen[dedupKey] = len(deduped)
		deduped = append(deduped, item)
	}

	for _, item := range deduped {
		if item.ServiceType == ServicePPPoE {
			pppoeCount++
		} else {
			hotspotCount++
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin subscriber sync for device %d: %w", deviceID, err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM subscriber_sessions WHERE device_id = ?`, deviceID); err != nil {
		return fmt.Errorf("clear previous subscriber sessions for device %d: %w", deviceID, err)
	}

	for start := 0; start < len(deduped); start += sessionBatchChunkSize {
		end := min(start+sessionBatchChunkSize, len(deduped))
		placeholders, args := buildSessionBatchArgs(deviceID, recordedAt, deduped[start:end])
		query := `INSERT INTO subscriber_sessions (
			device_id, service_type, session_key, username, ip_address, caller_id,
			uptime_seconds, started_at, rx_bps, tx_bps, recorded_at
		) VALUES ` + placeholders
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("insert subscriber sessions batch for device %d: %w", deviceID, err)
		}
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO subscriber_counts (device_id, recorded_at, pppoe_count, hotspot_count, total_count)
		 VALUES (?, ?, ?, ?, ?)`,
		deviceID, recordedAt, pppoeCount, hotspotCount, pppoeCount+hotspotCount,
	); err != nil {
		return fmt.Errorf("record subscriber count for device %d: %w", deviceID, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit subscriber sync for device %d: %w", deviceID, err)
	}
	return nil
}

func buildSessionBatchArgs(deviceID int64, recordedAt time.Time, chunk []SessionInput) (string, []any) {
	var placeholders strings.Builder
	placeholders.Grow(len(chunk) * 26)
	args := make([]any, 0, len(chunk)*11)

	for i, item := range chunk {
		if i > 0 {
			placeholders.WriteByte(',')
		}
		placeholders.WriteString("(?,?,?,?,?,?,?,?,?,?,?)")
		args = append(args,
			deviceID, string(item.ServiceType), item.SessionKey, item.Username,
			item.IPAddress, item.CallerID, item.UptimeSeconds, item.StartedAt.UTC(),
			nullUint64Ptr(item.RxBps), nullUint64Ptr(item.TxBps), recordedAt,
		)
	}
	return placeholders.String(), args
}

// PruneStaleSessions removes active session snapshots older than cutoff (e.g.
// routers unreachable for > 10 minutes).
func (s *MySQLStore) PruneStaleSessions(ctx context.Context, cutoff time.Time) (int64, error) {
	result, err := s.db.ExecContext(ctx,
		`DELETE FROM subscriber_sessions WHERE recorded_at < ?`,
		cutoff.UTC(),
	)
	if err != nil {
		return 0, fmt.Errorf("prune stale subscriber sessions: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("read pruned stale subscriber sessions: %w", err)
	}
	return deleted, nil
}

// PruneCountsBefore deletes expired subscriber_counts rows in bounded chunks.
func (s *MySQLStore) PruneCountsBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	cutoffUTC := cutoff.UTC()
	var total int64
	for {
		if ctx.Err() != nil {
			return total, ctx.Err()
		}
		result, err := s.db.ExecContext(ctx,
			`DELETE FROM subscriber_counts WHERE recorded_at < ? LIMIT ?`,
			cutoffUTC, countsPruneChunkSize,
		)
		if err != nil {
			return total, fmt.Errorf("prune subscriber counts before %s: %w", cutoffUTC.Format(time.RFC3339), err)
		}
		deleted, err := result.RowsAffected()
		if err != nil {
			return total, fmt.Errorf("read pruned subscriber counts: %w", err)
		}
		total += deleted
		if deleted < countsPruneChunkSize {
			break
		}
	}
	return total, nil
}

func (s *MySQLStore) Summary(ctx context.Context) (Summary, error) {
	now := s.nowFn().UTC()
	routers, err := s.listRouters(ctx, now)
	if err != nil {
		return Summary{}, err
	}
	return summarizeRouters(routers, 0), nil
}

func (s *MySQLStore) Snapshot(ctx context.Context, filter Filter) (Snapshot, error) {
	now := s.nowFn().UTC()
	rng := filter.Range
	if !rng.Valid() {
		rng = Range1h
	}

	routers, err := s.listRouters(ctx, now)
	if err != nil {
		return Snapshot{}, err
	}

	sessions, err := s.listSessions(ctx, filter, now.Add(-StaleThreshold))
	if err != nil {
		return Snapshot{}, err
	}

	trend, err := s.listTrend(ctx, filter.DeviceID, rng, now)
	if err != nil {
		return Snapshot{}, err
	}

	return Snapshot{
		Summary:     summarizeRouters(routers, filter.DeviceID),
		Routers:     routers,
		Sessions:    sessions,
		Trend:       trend,
		Range:       rng,
		GeneratedAt: now,
	}, nil
}

func (s *MySQLStore) listRouters(ctx context.Context, now time.Time) ([]RouterStatus, error) {
	staleCutoff := now.Add(-StaleThreshold)

	rows, err := s.db.QueryContext(ctx,
		`SELECT d.id, d.name, d.status,
		        latest.recorded_at,
		        COALESCE(sess.pppoe_count, 0),
		        COALESCE(sess.hotspot_count, 0)
		 FROM rtrwnet_devices d
		 LEFT JOIN (
		     SELECT device_id, MAX(recorded_at) AS recorded_at
		     FROM subscriber_counts
		     GROUP BY device_id
		 ) latest ON latest.device_id = d.id
		 LEFT JOIN (
		     SELECT device_id,
		            SUM(CASE WHEN service_type = 'pppoe' THEN 1 ELSE 0 END) AS pppoe_count,
		            SUM(CASE WHEN service_type = 'hotspot' THEN 1 ELSE 0 END) AS hotspot_count
		     FROM subscriber_sessions
		     WHERE recorded_at >= ?
		     GROUP BY device_id
		 ) sess ON sess.device_id = d.id
		 WHERE d.device_type = 'router'
		   AND d.connection_type IN ('api', 'http')
		 ORDER BY d.name ASC`,
		staleCutoff,
	)
	if err != nil {
		return nil, fmt.Errorf("list subscriber routers: %w", err)
	}
	defer rows.Close()

	routers := make([]RouterStatus, 0)
	for rows.Next() {
		var (
			item         RouterStatus
			lastSyncedAt sql.NullTime
		)
		if err := rows.Scan(
			&item.DeviceID, &item.DeviceName, &item.DeviceStatus,
			&lastSyncedAt, &item.PPPoECount, &item.HotspotCount,
		); err != nil {
			return nil, fmt.Errorf("scan subscriber router: %w", err)
		}
		if lastSyncedAt.Valid {
			t := lastSyncedAt.Time.UTC()
			item.LastSyncedAt = &t
		}
		item.Reachable = item.DeviceStatus == "online"
		item.Stale = !item.Reachable || item.LastSyncedAt == nil || item.LastSyncedAt.Before(staleCutoff)
		item.TotalCount = item.PPPoECount + item.HotspotCount
		routers = append(routers, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate subscriber routers: %w", err)
	}
	return routers, nil
}

func summarizeRouters(routers []RouterStatus, deviceID int64) Summary {
	var summary Summary
	for _, r := range routers {
		if deviceID > 0 && r.DeviceID != deviceID {
			continue
		}
		summary.RouterCount++
		if !r.Reachable {
			summary.UnreachableRouters++
		}
		summary.PPPoE += r.PPPoECount
		summary.Hotspot += r.HotspotCount
		summary.Total += r.TotalCount
	}
	return summary
}

func (s *MySQLStore) listSessions(ctx context.Context, filter Filter, staleCutoff time.Time) ([]Session, error) {
	conditions := []string{
		`d.device_type = 'router'`,
		`d.connection_type IN ('api', 'http')`,
		`s.recorded_at >= ?`,
	}
	args := []any{staleCutoff.UTC()}
	if filter.DeviceID > 0 {
		conditions = append(conditions, `s.device_id = ?`)
		args = append(args, filter.DeviceID)
	}
	if filter.Service.Valid() {
		conditions = append(conditions, `s.service_type = ?`)
		args = append(args, string(filter.Service))
	}

	query := `SELECT s.device_id, d.name, s.service_type, s.session_key, s.username,
		        s.ip_address, s.caller_id, s.uptime_seconds, s.started_at,
		        s.rx_bps, s.tx_bps, s.recorded_at
		 FROM subscriber_sessions s
		 INNER JOIN rtrwnet_devices d ON d.id = s.device_id
		 WHERE ` + strings.Join(conditions, ` AND `) + `
		 ORDER BY s.uptime_seconds ASC, s.username ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list subscriber sessions: %w", err)
	}
	defer rows.Close()

	sessions := make([]Session, 0)
	for rows.Next() {
		var (
			item        Session
			serviceType string
			rxBps       nullUint64
			txBps       nullUint64
		)
		if err := rows.Scan(
			&item.DeviceID, &item.DeviceName, &serviceType, &item.SessionKey, &item.Username,
			&item.IPAddress, &item.CallerID, &item.UptimeSeconds, &item.StartedAt,
			&rxBps, &txBps, &item.RecordedAt,
		); err != nil {
			return nil, fmt.Errorf("scan subscriber session: %w", err)
		}
		item.ServiceType = ServiceType(serviceType)
		item.StartedAt = item.StartedAt.UTC()
		item.RecordedAt = item.RecordedAt.UTC()
		item.RxBps = rxBps.Ptr()
		item.TxBps = txBps.Ptr()
		sessions = append(sessions, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate subscriber sessions: %w", err)
	}
	return sessions, nil
}

func (s *MySQLStore) listTrend(ctx context.Context, deviceID int64, rng Range, now time.Time) ([]TrendPoint, error) {
	cutoff := now.Add(-rng.Duration()).UTC()
	conditions := []string{
		`c.recorded_at >= ?`,
		`d.device_type = 'router'`,
		`d.connection_type IN ('api', 'http')`,
	}
	args := []any{cutoff}
	if deviceID > 0 {
		conditions = append(conditions, `c.device_id = ?`)
		args = append(args, deviceID)
	}

	query := `SELECT c.device_id, c.recorded_at, c.pppoe_count, c.hotspot_count
		 FROM subscriber_counts c
		 INNER JOIN rtrwnet_devices d ON d.id = c.device_id
		 WHERE ` + strings.Join(conditions, ` AND `) + `
		 ORDER BY c.recorded_at ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list subscriber trend: %w", err)
	}
	defer rows.Close()

	raw := make([]rawCountRow, 0)
	for rows.Next() {
		var r rawCountRow
		if err := rows.Scan(&r.DeviceID, &r.RecordedAt, &r.PPPoECount, &r.HotspotCount); err != nil {
			return nil, fmt.Errorf("scan subscriber trend row: %w", err)
		}
		r.RecordedAt = r.RecordedAt.UTC()
		raw = append(raw, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate subscriber trend rows: %w", err)
	}
	return aggregateTrend(raw, rng.BucketSeconds()), nil
}

// EvaluateDropCandidates returns the latest active count and peak count within
// window for every online router with a sample newer than freshness.
func (s *MySQLStore) EvaluateDropCandidates(ctx context.Context, window time.Duration, freshness time.Duration) ([]DropCandidate, error) {
	now := s.nowFn().UTC()
	if window <= 0 {
		window = 5 * time.Minute
	}
	if freshness <= 0 {
		freshness = 2 * time.Minute
	}
	windowCutoff := now.Add(-window)
	freshCutoff := now.Add(-freshness)

	rows, err := s.db.QueryContext(ctx,
		`SELECT c.device_id, d.name, c.recorded_at, c.pppoe_count, c.hotspot_count
		 FROM subscriber_counts c
		 INNER JOIN rtrwnet_devices d ON d.id = c.device_id
		 WHERE d.device_type = 'router'
		   AND d.connection_type IN ('api', 'http')
		   AND d.status = 'online'
		   AND c.recorded_at >= ?
		 ORDER BY c.device_id ASC, c.recorded_at ASC`,
		windowCutoff,
	)
	if err != nil {
		return nil, fmt.Errorf("query subscriber drop candidates: %w", err)
	}
	defer rows.Close()

	type stats struct {
		name           string
		latestAt       time.Time
		latestPPPoE    int
		latestHotspot  int
		peakPPPoE      int
		peakHotspot    int
	}
	byDevice := make(map[int64]*stats)
	order := make([]int64, 0)

	for rows.Next() {
		var (
			devID   int64
			devName string
			recAt   time.Time
			pppoe   int
			hotspot int
		)
		if err := rows.Scan(&devID, &devName, &recAt, &pppoe, &hotspot); err != nil {
			return nil, fmt.Errorf("scan subscriber drop candidate: %w", err)
		}
		recAt = recAt.UTC()
		st, ok := byDevice[devID]
		if !ok {
			st = &stats{name: devName}
			byDevice[devID] = st
			order = append(order, devID)
		}
		if pppoe > st.peakPPPoE {
			st.peakPPPoE = pppoe
		}
		if hotspot > st.peakHotspot {
			st.peakHotspot = hotspot
		}
		if recAt.After(st.latestAt) || st.latestAt.IsZero() {
			st.latestAt = recAt
			st.latestPPPoE = pppoe
			st.latestHotspot = hotspot
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate subscriber drop candidates: %w", err)
	}

	candidates := make([]DropCandidate, 0, len(order)*2)
	for _, devID := range order {
		st := byDevice[devID]
		if st.latestAt.Before(freshCutoff) {
			continue
		}
		candidates = append(candidates,
			DropCandidate{
				DeviceID:     devID,
				DeviceName:   st.name,
				ServiceType:  ServicePPPoE,
				CurrentCount: st.latestPPPoE,
				PeakCount:    st.peakPPPoE,
				RecordedAt:   st.latestAt,
			},
			DropCandidate{
				DeviceID:     devID,
				DeviceName:   st.name,
				ServiceType:  ServiceHotspot,
				CurrentCount: st.latestHotspot,
				PeakCount:    st.peakHotspot,
				RecordedAt:   st.latestAt,
			},
		)
	}
	return candidates, nil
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

func nullUint64Ptr(v *uint64) any {
	if v == nil {
		return nil
	}
	return *v
}
