package oltonu

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Store persists and queries OLT ONU state and operator aliases.
type Store interface {
	ListByDevice(ctx context.Context, deviceID int64, filter Filter) ([]ONU, Summary, error)
	ListAll(ctx context.Context, filter Filter) ([]ONUWithDevice, Summary, error)
	Get(ctx context.Context, deviceID, onuID int64) (ONU, error)
	UpdateAlias(ctx context.Context, deviceID, onuID int64, alias string) (ONU, error)
	Archive(ctx context.Context, deviceID, onuID int64, reason string) (ONU, error)
	Restore(ctx context.Context, deviceID, onuID int64) (ONU, error)
	AutoArchiveStaleOffline(ctx context.Context, olderThanDays int, now time.Time) (int64, error)
	SyncDeviceONUs(ctx context.Context, deviceID int64, polled []PolledONU, polledAt time.Time) error
}

type MySQLStore struct {
	db *sql.DB
}

func NewMySQLStore(db *sql.DB) *MySQLStore {
	return &MySQLStore{db: db}
}

const selectColumns = `o.id, o.device_id, o.onu_key, o.pon_port, o.onu_number, o.mac_address,
	o.olt_name, o.alias, o.status, o.tx_power_dbm, o.rx_power_dbm, o.distance_m,
	o.temperature_c, o.olt_uptime_sec, o.status_changed_at, o.last_online_at,
	o.last_offline_at, o.last_downtime_sec, o.last_polled_at, o.archived_at,
	o.archive_reason, o.created_at, o.updated_at`

func (s *MySQLStore) ListByDevice(ctx context.Context, deviceID int64, filter Filter) ([]ONU, Summary, error) {
	filter.DeviceID = deviceID
	rowsWithDevice, summary, err := s.ListAll(ctx, filter)
	if err != nil {
		return nil, Summary{}, err
	}
	items := make([]ONU, 0, len(rowsWithDevice))
	for _, row := range rowsWithDevice {
		items = append(items, row.ONU)
	}
	return items, summary, nil
}

func (s *MySQLStore) ListAll(ctx context.Context, filter Filter) ([]ONUWithDevice, Summary, error) {
	query := `SELECT ` + selectColumns + `, d.name, d.ip_address
		FROM olt_onus o
		INNER JOIN rtrwnet_devices d ON d.id = o.device_id`

	conditions := make([]string, 0, 5)
	args := make([]any, 0, 8)

	archivedMode := strings.ToLower(strings.TrimSpace(filter.Archived))
	switch archivedMode {
	case "all":
		// Return both active and archived ONUs.
	case "only", "1", "true":
		conditions = append(conditions, `o.archived_at IS NOT NULL`)
	default:
		conditions = append(conditions, `o.archived_at IS NULL`)
	}

	if filter.DeviceID > 0 {
		conditions = append(conditions, `o.device_id = ?`)
		args = append(args, filter.DeviceID)
	}
	if filter.Status != "" {
		conditions = append(conditions, `o.status = ?`)
		args = append(args, filter.Status)
	}
	if pon := strings.TrimSpace(filter.PONPort); pon != "" {
		conditions = append(conditions, `o.pon_port = ?`)
		args = append(args, pon)
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		like := "%" + search + "%"
		conditions = append(conditions, `(o.alias LIKE ? OR o.olt_name LIKE ? OR o.mac_address LIKE ? OR o.pon_port LIKE ?)`)
		args = append(args, like, like, like, like)
	}

	if len(conditions) > 0 {
		query += ` WHERE ` + strings.Join(conditions, ` AND `)
	}
	query += ` ORDER BY o.device_id ASC, o.pon_port ASC, o.onu_number ASC, o.id ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, Summary{}, fmt.Errorf("list olt onus: %w", err)
	}
	defer rows.Close()

	now := time.Now().UTC()
	items := make([]ONUWithDevice, 0)
	for rows.Next() {
		var item ONUWithDevice
		var oltUptime *uint64
		item.ONU, oltUptime, err = scanONU(rows, &item.DeviceName, &item.DeviceIP)
		if err != nil {
			return nil, Summary{}, fmt.Errorf("scan olt onu: %w", err)
		}
		enrichDurations(&item.ONU, oltUptime, now)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, Summary{}, fmt.Errorf("iterate olt onus: %w", err)
	}

	summary := computeSummary(items, func(item ONUWithDevice) (Status, *float64, bool) {
		return item.Status, item.RxPowerDBm, item.ArchivedAt != nil
	})
	if archivedMode != "all" && archivedMode != "only" && archivedMode != "1" && archivedMode != "true" {
		countQuery := `SELECT COUNT(*) FROM olt_onus WHERE archived_at IS NOT NULL`
		var countArgs []any
		if filter.DeviceID > 0 {
			countQuery += ` AND device_id = ?`
			countArgs = append(countArgs, filter.DeviceID)
		}
		_ = s.db.QueryRowContext(ctx, countQuery, countArgs...).Scan(&summary.Archived)
	}
	return items, summary, nil
}

func (s *MySQLStore) Get(ctx context.Context, deviceID, onuID int64) (ONU, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+selectColumns+` FROM olt_onus o WHERE o.device_id = ? AND o.id = ?`,
		deviceID, onuID,
	)

	item, oltUptime, err := scanONU(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ONU{}, ErrNotFound
	}
	if err != nil {
		return ONU{}, fmt.Errorf("get olt onu %d: %w", onuID, err)
	}
	enrichDurations(&item, oltUptime, time.Now().UTC())
	return item, nil
}

func (s *MySQLStore) UpdateAlias(ctx context.Context, deviceID, onuID int64, alias string) (ONU, error) {
	trimmed := strings.TrimSpace(alias)
	result, err := s.db.ExecContext(ctx,
		`UPDATE olt_onus SET alias = ? WHERE device_id = ? AND id = ?`,
		trimmed, deviceID, onuID,
	)
	if err != nil {
		return ONU{}, fmt.Errorf("update onu %d alias: %w", onuID, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return ONU{}, fmt.Errorf("read updated onu rows: %w", err)
	}
	if affected == 0 {
		if _, err := s.Get(ctx, deviceID, onuID); err != nil {
			return ONU{}, err
		}
	}

	return s.Get(ctx, deviceID, onuID)
}

func (s *MySQLStore) Archive(ctx context.Context, deviceID, onuID int64, reason string) (ONU, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "manual"
	}
	now := time.Now().UTC()
	result, err := s.db.ExecContext(ctx,
		`UPDATE olt_onus
		 SET archived_at = COALESCE(archived_at, ?),
		     archive_reason = ?
		 WHERE device_id = ? AND id = ?`,
		now, reason, deviceID, onuID,
	)
	if err != nil {
		return ONU{}, fmt.Errorf("archive onu %d: %w", onuID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return ONU{}, fmt.Errorf("read archived onu rows: %w", err)
	}
	if affected == 0 {
		if _, err := s.Get(ctx, deviceID, onuID); err != nil {
			return ONU{}, err
		}
	}
	return s.Get(ctx, deviceID, onuID)
}

func (s *MySQLStore) Restore(ctx context.Context, deviceID, onuID int64) (ONU, error) {
	result, err := s.db.ExecContext(ctx,
		`UPDATE olt_onus
		 SET archived_at = NULL,
		     archive_reason = ''
		 WHERE device_id = ? AND id = ?`,
		deviceID, onuID,
	)
	if err != nil {
		return ONU{}, fmt.Errorf("restore onu %d: %w", onuID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return ONU{}, fmt.Errorf("read restored onu rows: %w", err)
	}
	if affected == 0 {
		if _, err := s.Get(ctx, deviceID, onuID); err != nil {
			return ONU{}, err
		}
	}
	return s.Get(ctx, deviceID, onuID)
}

// AutoArchiveStaleOffline archives ONUs that have been continuously offline for
// at least olderThanDays days so decommissioned/replaced field units stop
// polluting active ONU totals and NOC optical SLA scores.
func (s *MySQLStore) AutoArchiveStaleOffline(ctx context.Context, olderThanDays int, now time.Time) (int64, error) {
	if olderThanDays <= 0 {
		return 0, nil
	}
	ref := now.UTC()
	if ref.IsZero() {
		ref = time.Now().UTC()
	}
	cutoff := ref.AddDate(0, 0, -olderThanDays)

	result, err := s.db.ExecContext(ctx,
		`UPDATE olt_onus
		 SET archived_at = ?,
		     archive_reason = 'auto'
		 WHERE archived_at IS NULL
		   AND status = 'offline'
		   AND COALESCE(status_changed_at, last_offline_at, created_at) <= ?`,
		ref, cutoff,
	)
	if err != nil {
		return 0, fmt.Errorf("auto-archive stale offline onus (>%dd): %w", olderThanDays, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("read auto-archived onu count: %w", err)
	}
	return affected, nil
}

type existingONUState struct {
	macAddress      string
	status          Status
	statusChangedAt *time.Time
	lastOnlineAt    *time.Time
	lastOfflineAt   *time.Time
	lastDowntimeSec *uint64
	archivedAt      *time.Time
	archiveReason   string
}

func (s *MySQLStore) SyncDeviceONUs(ctx context.Context, deviceID int64, polled []PolledONU, polledAt time.Time) error {
	now := polledAt.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin sync olt onus tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	existingRows, err := tx.QueryContext(ctx,
		`SELECT onu_key, mac_address, status, status_changed_at, last_online_at, last_offline_at, last_downtime_sec, archived_at, archive_reason
		 FROM olt_onus WHERE device_id = ?`,
		deviceID,
	)
	if err != nil {
		return fmt.Errorf("load existing onus for device %d: %w", deviceID, err)
	}

	existing := make(map[string]existingONUState)
	for existingRows.Next() {
		var (
			key             string
			macAddress      string
			status          Status
			changedAt       sql.NullTime
			lastOnline      sql.NullTime
			lastOffline     sql.NullTime
			lastDowntimeSec sql.NullInt64
			archivedAt      sql.NullTime
			archiveReason   string
		)
		if err := existingRows.Scan(&key, &macAddress, &status, &changedAt, &lastOnline, &lastOffline, &lastDowntimeSec, &archivedAt, &archiveReason); err != nil {
			_ = existingRows.Close()
			return fmt.Errorf("scan existing onu state: %w", err)
		}
		existing[key] = existingONUState{
			macAddress:      macAddress,
			status:          status,
			statusChangedAt: ptrTime(changedAt),
			lastOnlineAt:    ptrTime(lastOnline),
			lastOfflineAt:   ptrTime(lastOffline),
			lastDowntimeSec: ptrUint64FromNullInt64(lastDowntimeSec),
			archivedAt:      ptrTime(archivedAt),
			archiveReason:   archiveReason,
		}
	}
	if err := existingRows.Err(); err != nil {
		_ = existingRows.Close()
		return fmt.Errorf("iterate existing onus: %w", err)
	}
	_ = existingRows.Close()

	seenKeys := make(map[string]struct{}, len(polled))
	for _, item := range polled {
		if item.ONUKey == "" {
			continue
		}
		seenKeys[item.ONUKey] = struct{}{}

		prev, hasPrev := existing[item.ONUKey]
		nextState := transitionState(prev, hasPrev, item.Status, now)
		archivedAt, archiveReason := resolveArchiveState(prev, hasPrev, item.Status, item.MACAddress)

		var oltUptime *uint64
		if item.Status == StatusOnline && item.OLTUptimeSec != nil {
			v := *item.OLTUptimeSec
			oltUptime = &v
		}

		_, err := tx.ExecContext(ctx,
			`INSERT INTO olt_onus (
				device_id, onu_key, pon_port, onu_number, mac_address, olt_name,
				status, tx_power_dbm, rx_power_dbm, distance_m, temperature_c,
				olt_uptime_sec, status_changed_at, last_online_at, last_offline_at,
				last_downtime_sec, last_polled_at, archived_at, archive_reason
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
				pon_port = VALUES(pon_port),
				onu_number = VALUES(onu_number),
				mac_address = VALUES(mac_address),
				olt_name = VALUES(olt_name),
				status = VALUES(status),
				tx_power_dbm = VALUES(tx_power_dbm),
				rx_power_dbm = VALUES(rx_power_dbm),
				distance_m = VALUES(distance_m),
				temperature_c = VALUES(temperature_c),
				olt_uptime_sec = VALUES(olt_uptime_sec),
				status_changed_at = VALUES(status_changed_at),
				last_online_at = VALUES(last_online_at),
				last_offline_at = VALUES(last_offline_at),
				last_downtime_sec = VALUES(last_downtime_sec),
				last_polled_at = VALUES(last_polled_at),
				archived_at = VALUES(archived_at),
				archive_reason = VALUES(archive_reason)`,
			deviceID, item.ONUKey, item.PONPort, item.ONUNumber, item.MACAddress, item.OLTName,
			item.Status, nullFloat64(item.TxPowerDBm), nullFloat64(item.RxPowerDBm),
			nullUint32(item.DistanceM), nullFloat64(item.TemperatureC),
			nullUint64(oltUptime), nullTime(nextState.statusChangedAt),
			nullTime(nextState.lastOnlineAt), nullTime(nextState.lastOfflineAt),
			nullUint64(nextState.lastDowntimeSec), now, nullTime(archivedAt), archiveReason,
		)
		if err != nil {
			return fmt.Errorf("upsert onu %s on device %d: %w", item.ONUKey, deviceID, err)
		}
	}

	if len(seenKeys) > 0 {
		for key := range existing {
			if _, keep := seenKeys[key]; keep {
				continue
			}
			if _, err := tx.ExecContext(ctx,
				`DELETE FROM olt_onus WHERE device_id = ? AND onu_key = ?`,
				deviceID, key,
			); err != nil {
				return fmt.Errorf("remove stale onu %s on device %d: %w", key, deviceID, err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit sync olt onus: %w", err)
	}
	return nil
}

// resolveArchiveState preserves an ONU's archived status across subsequent
// SNMP polls while it remains offline with the same MAC, and automatically
// unarchives it if the ONU comes back online or a new MAC appears on the slot.
func resolveArchiveState(prev existingONUState, hasPrev bool, nextStatus Status, nextMAC string) (*time.Time, string) {
	if !hasPrev || prev.archivedAt == nil {
		return nil, ""
	}
	if nextStatus == StatusOnline {
		return nil, ""
	}
	prevMAC := strings.TrimSpace(prev.macAddress)
	currMAC := strings.TrimSpace(nextMAC)
	if currMAC != "" && prevMAC != "" && !strings.EqualFold(currMAC, prevMAC) {
		return nil, ""
	}
	return prev.archivedAt, prev.archiveReason
}

func transitionState(prev existingONUState, hasPrev bool, nextStatus Status, now time.Time) existingONUState {
	if !hasPrev {
		state := existingONUState{
			status:          nextStatus,
			statusChangedAt: &now,
		}
		switch nextStatus {
		case StatusOnline:
			state.lastOnlineAt = &now
		case StatusOffline:
			state.lastOfflineAt = &now
		}
		return state
	}

	state := prev
	state.status = nextStatus

	switch nextStatus {
	case StatusOnline:
		if prev.status != StatusOnline {
			if prev.status == StatusOffline && prev.statusChangedAt != nil {
				secs := uint64(maxSeconds(now.Sub(*prev.statusChangedAt)))
				state.lastDowntimeSec = &secs
			}
			state.statusChangedAt = &now
		} else if state.statusChangedAt == nil {
			state.statusChangedAt = &now
		}
		state.lastOnlineAt = &now
	case StatusOffline:
		if prev.status != StatusOffline {
			state.statusChangedAt = &now
			state.lastOfflineAt = &now
		} else if state.statusChangedAt == nil {
			state.statusChangedAt = &now
		}
	default:
		if prev.status != nextStatus {
			state.statusChangedAt = &now
		}
	}

	return state
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanONU(s rowScanner, extraDest ...any) (ONU, *uint64, error) {
	var (
		item            ONU
		txPower         sql.NullFloat64
		rxPower         sql.NullFloat64
		distance        sql.NullInt64
		temperature     sql.NullFloat64
		oltUptime       sql.NullInt64
		statusChangedAt sql.NullTime
		lastOnlineAt    sql.NullTime
		lastOfflineAt   sql.NullTime
		lastDowntimeSec sql.NullInt64
		lastPolledAt    sql.NullTime
		archivedAt      sql.NullTime
	)

	dest := []any{
		&item.ID,
		&item.DeviceID,
		&item.ONUKey,
		&item.PONPort,
		&item.ONUNumber,
		&item.MACAddress,
		&item.OLTName,
		&item.Alias,
		&item.Status,
		&txPower,
		&rxPower,
		&distance,
		&temperature,
		&oltUptime,
		&statusChangedAt,
		&lastOnlineAt,
		&lastOfflineAt,
		&lastDowntimeSec,
		&lastPolledAt,
		&archivedAt,
		&item.ArchiveReason,
		&item.CreatedAt,
		&item.UpdatedAt,
	}
	dest = append(dest, extraDest...)

	if err := s.Scan(dest...); err != nil {
		return ONU{}, nil, err
	}

	item.TxPowerDBm = ptrFloat64(txPower)
	item.RxPowerDBm = ptrFloat64(rxPower)
	item.DistanceM = ptrUint32FromNullInt64(distance)
	item.TemperatureC = ptrFloat64(temperature)
	item.StatusChangedAt = ptrTime(statusChangedAt)
	item.LastOnlineAt = ptrTime(lastOnlineAt)
	item.LastOfflineAt = ptrTime(lastOfflineAt)
	item.LastDowntimeSeconds = ptrUint64FromNullInt64(lastDowntimeSec)
	item.LastPolledAt = ptrTime(lastPolledAt)
	item.ArchivedAt = ptrTime(archivedAt)

	return item, ptrUint64FromNullInt64(oltUptime), nil
}

func ptrTime(v sql.NullTime) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time
	return &t
}

func ptrFloat64(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	val := v.Float64
	return &val
}

func ptrUint32FromNullInt64(v sql.NullInt64) *uint32 {
	if !v.Valid || v.Int64 < 0 {
		return nil
	}
	val := uint32(v.Int64)
	return &val
}

func ptrUint64FromNullInt64(v sql.NullInt64) *uint64 {
	if !v.Valid || v.Int64 < 0 {
		return nil
	}
	val := uint64(v.Int64)
	return &val
}

func nullTime(v *time.Time) any {
	if v == nil {
		return nil
	}
	return v.UTC()
}

func nullFloat64(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullUint32(v *uint32) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullUint64(v *uint64) any {
	if v == nil {
		return nil
	}
	return *v
}
