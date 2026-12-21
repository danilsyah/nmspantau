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
	uplink_interface, status, last_seen_at, created_at, updated_at`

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

// MarkSeen records a successful SNMP response so the inventory reflects that
// the device is reachable.
func (s *MySQLStore) MarkSeen(ctx context.Context, id int64, seenAt time.Time) error {
	result, err := s.db.ExecContext(ctx,
		`UPDATE rtrwnet_devices SET status = ?, last_seen_at = ? WHERE id = ?`,
		StatusOnline, seenAt, id,
	)
	if err != nil {
		return fmt.Errorf("mark device %d seen: %w", id, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read updated rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkOffline records that a periodic poll failed to reach the device without
// overwriting its last_seen_at timestamp.
func (s *MySQLStore) MarkOffline(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx,
		`UPDATE rtrwnet_devices SET status = ? WHERE id = ?`,
		StatusOffline, id,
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
		item     Device
		lastSeen sql.NullTime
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

	return item, nil
}
