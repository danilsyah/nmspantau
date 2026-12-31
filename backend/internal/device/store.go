package device

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrNotFound = errors.New("device not found")
)

type Filter struct {
	Search string
	Status Status
}

// Store is the persistence boundary for devices. It is an interface so HTTP
// handlers can be tested without a live database.
type Store interface {
	List(ctx context.Context, filter Filter) ([]Device, error)
	Get(ctx context.Context, id int64) (Device, error)
	Create(ctx context.Context, input Input) (Device, error)
	Update(ctx context.Context, id int64, input Input) (Device, error)
	Delete(ctx context.Context, id int64) error
	MarkSeen(ctx context.Context, id int64, seenAt time.Time) error
	MarkOffline(ctx context.Context, id int64) error
}

type MySQLStore struct {
	db *sql.DB
}

func NewMySQLStore(db *sql.DB) *MySQLStore {
	return &MySQLStore{db: db}
}

const selectColumns = `id, name, device_type, connection_type, ip_address,
	snmp_community, snmp_version, snmp_port,
	mikrotik_username, mikrotik_password, mikrotik_port, mikrotik_use_tls,
	uplink_interface, status, last_seen_at,
	uptime_seconds, status_changed_at, last_offline_at, last_downtime_sec,
	created_at, updated_at`

func (s *MySQLStore) List(ctx context.Context, filter Filter) ([]Device, error) {
	query := `SELECT ` + selectColumns + ` FROM rtrwnet_devices`
	conditions := make([]string, 0, 2)
	args := make([]any, 0, 3)

	if filter.Search != "" {
		conditions = append(conditions, `(name LIKE ? OR ip_address LIKE ?)`)
		like := "%" + filter.Search + "%"
		args = append(args, like, like)
	}
	if filter.Status != "" {
		conditions = append(conditions, `status = ?`)
		args = append(args, filter.Status)
	}
	if len(conditions) > 0 {
		query += ` WHERE ` + strings.Join(conditions, ` AND `)
	}
	query += ` ORDER BY name ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	defer rows.Close()

	devices := make([]Device, 0)
	for rows.Next() {
		item, err := scanDevice(rows)
		if err != nil {
			return nil, fmt.Errorf("scan device: %w", err)
		}
		devices = append(devices, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate devices: %w", err)
	}

	return devices, nil
}

func (s *MySQLStore) Get(ctx context.Context, id int64) (Device, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+selectColumns+` FROM rtrwnet_devices WHERE id = ?`,
		id,
	)

	item, err := scanDevice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Device{}, ErrNotFound
	}
	if err != nil {
		return Device{}, fmt.Errorf("get device %d: %w", id, err)
	}
	return item, nil
}

func (s *MySQLStore) Create(ctx context.Context, input Input) (Device, error) {
	result, err := s.db.ExecContext(ctx,
		`INSERT INTO rtrwnet_devices (
			name, device_type, connection_type, ip_address,
			snmp_community, snmp_version, snmp_port,
			mikrotik_username, mikrotik_password, mikrotik_port, mikrotik_use_tls,
			uplink_interface
		 ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		input.Name, input.DeviceType, input.ConnectionType, input.IPAddress,
		input.SNMPCommunity, input.SNMPVersion, input.SNMPPort,
		input.MikrotikUsername, input.MikrotikPassword, input.MikrotikPort, input.MikrotikUseTLS,
		input.UplinkInterface,
	)
	if err != nil {
		return Device{}, fmt.Errorf("create device: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return Device{}, fmt.Errorf("read inserted device id: %w", err)
	}
	return s.Get(ctx, id)
}

func (s *MySQLStore) Update(ctx context.Context, id int64, input Input) (Device, error) {
	result, err := s.db.ExecContext(ctx,
		`UPDATE rtrwnet_devices
		 SET name = ?, device_type = ?, connection_type = ?, ip_address = ?,
		     snmp_community = ?, snmp_version = ?, snmp_port = ?,
		     mikrotik_username = ?, mikrotik_password = ?, mikrotik_port = ?, mikrotik_use_tls = ?,
		     uplink_interface = ?
		 WHERE id = ?`,
		input.Name, input.DeviceType, input.ConnectionType, input.IPAddress,
		input.SNMPCommunity, input.SNMPVersion, input.SNMPPort,
		input.MikrotikUsername, input.MikrotikPassword, input.MikrotikPort, input.MikrotikUseTLS,
		input.UplinkInterface,
		id,
	)
	if err != nil {
		return Device{}, fmt.Errorf("update device %d: %w", id, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return Device{}, fmt.Errorf("read updated rows: %w", err)
	}
	if affected == 0 {
		// MariaDB reports zero affected rows when the payload is unchanged.
		if _, err := s.Get(ctx, id); err != nil {
			return Device{}, err
		}
	}

	return s.Get(ctx, id)
}

// MarkSeen records a successful device poll so inventory reflects online state.
func (s *MySQLStore) MarkSeen(ctx context.Context, id int64, seenAt time.Time) error {
	return s.MarkSeenWithUptime(ctx, id, seenAt, nil)
}

// MarkSeenWithUptime records a successful poll along with optional hardware
// uptime (in seconds). When recovering from offline, it computes and stores
// last_downtime_sec and updates status_changed_at.
func (s *MySQLStore) MarkSeenWithUptime(ctx context.Context, id int64, seenAt time.Time, uptimeSec *uint64) error {
	at := seenAt.UTC()
	if at.IsZero() {
		at = time.Now().UTC()
	}
	var uptimeVal any
	if uptimeSec != nil {
		uptimeVal = *uptimeSec
	}

	result, err := s.db.ExecContext(ctx,
		`UPDATE rtrwnet_devices
		 SET last_downtime_sec = CASE
		         WHEN status = 'offline' THEN GREATEST(0, TIMESTAMPDIFF(SECOND, COALESCE(status_changed_at, last_offline_at, ?), ?))
		         ELSE last_downtime_sec
		     END,
		     status_changed_at = CASE
		         WHEN status <> 'online' OR status_changed_at IS NULL THEN ?
		         ELSE status_changed_at
		     END,
		     uptime_seconds = COALESCE(?, uptime_seconds),
		     status = ?,
		     last_seen_at = ?
		 WHERE id = ?`,
		at, at, at, uptimeVal, StatusOnline, at, id,
	)
	if err != nil {
		return fmt.Errorf("mark device %d seen: %w", id, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read updated rows: %w", err)
	}
	if affected == 0 {
		if _, err := s.Get(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// MarkOffline records that a device is confirmed unreachable starting now.
func (s *MySQLStore) MarkOffline(ctx context.Context, id int64) error {
	return s.MarkOfflineAt(ctx, id, time.Now().UTC())
}

// MarkOfflineAt records that a device became unreachable at offlineSince without
// overwriting its last_seen_at timestamp. It stamps status_changed_at and
// last_offline_at only upon entering offline so downtime accumulates from the
// first failed poll.
func (s *MySQLStore) MarkOfflineAt(ctx context.Context, id int64, offlineSince time.Time) error {
	at := offlineSince.UTC()
	if at.IsZero() {
		at = time.Now().UTC()
	}
	result, err := s.db.ExecContext(ctx,
		`UPDATE rtrwnet_devices
		 SET status_changed_at = CASE
		         WHEN status <> 'offline' OR status_changed_at IS NULL THEN ?
		         ELSE status_changed_at
		     END,
		     last_offline_at = CASE
		         WHEN status <> 'offline' OR last_offline_at IS NULL THEN ?
		         ELSE last_offline_at
		     END,
		     uptime_seconds = NULL,
		     status = ?
		 WHERE id = ?`,
		at, at, StatusOffline, id,
	)
	if err != nil {
		return fmt.Errorf("mark device %d offline: %w", id, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read updated rows: %w", err)
	}
	if affected == 0 {
		if _, err := s.Get(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *MySQLStore) Delete(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM rtrwnet_devices WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete device %d: %w", id, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanDevice(s scanner) (Device, error) {
	var (
		item            Device
		lastSeen        sql.NullTime
		uptimeSec       sql.NullInt64
		statusChangedAt sql.NullTime
		lastOfflineAt   sql.NullTime
		lastDowntimeSec sql.NullInt64
	)

	err := s.Scan(
		&item.ID,
		&item.Name,
		&item.DeviceType,
		&item.ConnectionType,
		&item.IPAddress,
		&item.SNMPCommunity,
		&item.SNMPVersion,
		&item.SNMPPort,
		&item.MikrotikUsername,
		&item.MikrotikPassword,
		&item.MikrotikPort,
		&item.MikrotikUseTLS,
		&item.UplinkInterface,
		&item.Status,
		&lastSeen,
		&uptimeSec,
		&statusChangedAt,
		&lastOfflineAt,
		&lastDowntimeSec,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		return Device{}, err
	}
	item.HasMikrotikPassword = item.MikrotikPassword != ""
	item.UplinkInterfaces = ParseUplinkInterfaces(item.UplinkInterface)
	if lastSeen.Valid {
		value := lastSeen.Time
		item.LastSeenAt = &value
	}
	if statusChangedAt.Valid {
		value := statusChangedAt.Time
		item.StatusChangedAt = &value
	}
	if lastOfflineAt.Valid {
		value := lastOfflineAt.Time
		item.LastOfflineAt = &value
	}
	if lastDowntimeSec.Valid && lastDowntimeSec.Int64 >= 0 {
		value := uint64(lastDowntimeSec.Int64)
		item.LastDowntimeSeconds = &value
	}

	now := time.Now().UTC()
	switch item.Status {
	case StatusOnline:
		if uptimeSec.Valid && uptimeSec.Int64 >= 0 {
			val := uint64(uptimeSec.Int64)
			item.UptimeSeconds = &val
		} else if item.StatusChangedAt != nil {
			if d := now.Sub(*item.StatusChangedAt); d > 0 {
				val := uint64(d.Seconds())
				item.UptimeSeconds = &val
			}
		}
	case StatusOffline:
		ref := item.StatusChangedAt
		if ref == nil {
			ref = item.LastOfflineAt
		}
		if ref != nil {
			secs := uint64(0)
			if d := now.Sub(*ref); d > 0 {
				secs = uint64(d.Seconds())
			}
			item.DowntimeSeconds = &secs
		}
	}

	return item, nil
}
