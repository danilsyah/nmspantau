// Package appsettings stores general application settings such as the app name
// shown in the UI and the WiFi brand name displayed in alert notifications.
package appsettings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// DefaultAppName is shown in the UI when no custom application name has been
// saved yet. DefaultBrandName is used in notification headers when no custom
// WiFi brand name has been saved yet.
const (
	DefaultAppName                   = "Jaringanku"
	DefaultBrandName                 = "RT/RWNet"
	DefaultSubscriberDropEnabled     = true
	DefaultSubscriberDropPercent     = 20
	DefaultSubscriberDropMinSessions = 10
	DefaultONUAutoArchiveDays        = 7
	MaxONUAutoArchiveDays            = 365
)

type ONUMaintenanceSettings struct {
	AutoArchiveDays int
	UpdatedAt       *time.Time
}

type ONUMaintenanceInput struct {
	AutoArchiveDays int `json:"autoArchiveDays"`
}

func (in ONUMaintenanceInput) Validate() error {
	fields := make(map[string]string)
	if in.AutoArchiveDays < 0 || in.AutoArchiveDays > MaxONUAutoArchiveDays {
		fields["autoArchiveDays"] = "Batas hari auto-arsip harus antara 0 hingga 365 hari (0 = nonaktif)."
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

type ONUMaintenanceReader interface {
	GetONUMaintenance(ctx context.Context) (ONUMaintenanceSettings, error)
}

type ONUMaintenanceStore interface {
	ONUMaintenanceReader
	SaveONUMaintenance(ctx context.Context, settings ONUMaintenanceSettings) error
}

type SubscriberAlertSettings struct {
	Enabled     bool
	DropPercent int
	MinSessions int
	UpdatedAt   *time.Time
}

type SubscriberAlertInput struct {
	Enabled     bool `json:"enabled"`
	DropPercent int  `json:"dropPercent"`
	MinSessions int  `json:"minSessions"`
}

func (in SubscriberAlertInput) Validate() error {
	fields := make(map[string]string)
	if in.DropPercent < 5 || in.DropPercent > 90 {
		fields["dropPercent"] = "Ambang penurunan harus antara 5% hingga 90%."
	}
	if in.MinSessions < 1 || in.MinSessions > 100000 {
		fields["minSessions"] = "Minimal sesi aktif harus antara 1 hingga 100.000."
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

type SubscriberAlertReader interface {
	GetSubscriberAlert(ctx context.Context) (SubscriberAlertSettings, error)
}

type SubscriberAlertStore interface {
	SubscriberAlertReader
	SaveSubscriberAlert(ctx context.Context, settings SubscriberAlertSettings) error
}

const (
	minNameLength = 2
	maxNameLength = 80
)

type Settings struct {
	AppName   string
	BrandName string
	UpdatedAt *time.Time
}

// EffectiveAppName returns the trimmed app name or DefaultAppName when empty.
func (s Settings) EffectiveAppName() string {
	if trimmed := strings.TrimSpace(s.AppName); trimmed != "" {
		return trimmed
	}
	return DefaultAppName
}

// EffectiveBrandName returns the trimmed brand name or DefaultBrandName when empty.
func (s Settings) EffectiveBrandName() string {
	if trimmed := strings.TrimSpace(s.BrandName); trimmed != "" {
		return trimmed
	}
	return DefaultBrandName
}

type Input struct {
	AppName   string `json:"appName"`
	BrandName string `json:"brandName"`
}

func (in *Input) Normalize() {
	in.AppName = strings.TrimSpace(in.AppName)
	in.BrandName = strings.TrimSpace(in.BrandName)
}

type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("app settings validation failed on %d field(s)", len(e.Fields))
}

func (in Input) Validate() error {
	fields := make(map[string]string)

	appRunes := len([]rune(in.AppName))
	switch {
	case appRunes < minNameLength:
		fields["appName"] = "Nama aplikasi minimal 2 karakter."
	case appRunes > maxNameLength:
		fields["appName"] = "Nama aplikasi maksimal 80 karakter."
	case strings.ContainsAny(in.AppName, "\r\n"):
		fields["appName"] = "Nama aplikasi harus satu baris tanpa enter."
	}

	brandRunes := len([]rune(in.BrandName))
	switch {
	case brandRunes < minNameLength:
		fields["brandName"] = "Nama brand WiFi minimal 2 karakter."
	case brandRunes > maxNameLength:
		fields["brandName"] = "Nama brand WiFi maksimal 80 karakter."
	case strings.ContainsAny(in.BrandName, "\r\n"):
		fields["brandName"] = "Nama brand WiFi harus satu baris tanpa enter."
	}

	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

type Reader interface {
	Get(ctx context.Context) (Settings, error)
}

type Store interface {
	Reader
	Save(ctx context.Context, settings Settings) error
}

type MySQLStore struct {
	db *sql.DB
}

func NewMySQLStore(db *sql.DB) *MySQLStore {
	return &MySQLStore{db: db}
}

func (s *MySQLStore) Get(ctx context.Context) (Settings, error) {
	var (
		settings  Settings
		updatedAt sql.NullTime
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT app_name, brand_name, updated_at FROM app_settings WHERE id = 1`,
	).Scan(&settings.AppName, &settings.BrandName, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Settings{AppName: DefaultAppName, BrandName: DefaultBrandName}, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("get app settings: %w", err)
	}
	settings.AppName = settings.EffectiveAppName()
	settings.BrandName = settings.EffectiveBrandName()
	if updatedAt.Valid {
		at := updatedAt.Time
		settings.UpdatedAt = &at
	}
	return settings, nil
}

func (s *MySQLStore) Save(ctx context.Context, settings Settings) error {
	appName := settings.EffectiveAppName()
	brand := settings.EffectiveBrandName()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO app_settings (id, app_name, brand_name) VALUES (1, ?, ?)
		 ON DUPLICATE KEY UPDATE
		     app_name = VALUES(app_name),
		     brand_name = VALUES(brand_name),
		     updated_at = CURRENT_TIMESTAMP`,
		appName,
		brand,
	)
	if err != nil {
		return fmt.Errorf("save app settings: %w", err)
	}
	return nil
}

func (s *MySQLStore) GetSubscriberAlert(ctx context.Context) (SubscriberAlertSettings, error) {
	var (
		enabled     bool
		dropPercent int
		minSessions int
		updatedAt   sql.NullTime
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT subscriber_drop_enabled, subscriber_drop_percent, subscriber_drop_min_sessions, updated_at
		 FROM app_settings WHERE id = 1`,
	).Scan(&enabled, &dropPercent, &minSessions, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return SubscriberAlertSettings{
			Enabled:     DefaultSubscriberDropEnabled,
			DropPercent: DefaultSubscriberDropPercent,
			MinSessions: DefaultSubscriberDropMinSessions,
		}, nil
	}
	if err != nil {
		return SubscriberAlertSettings{}, fmt.Errorf("get subscriber alert settings: %w", err)
	}
	if dropPercent < 5 || dropPercent > 90 {
		dropPercent = DefaultSubscriberDropPercent
	}
	if minSessions < 1 {
		minSessions = DefaultSubscriberDropMinSessions
	}
	out := SubscriberAlertSettings{
		Enabled:     enabled,
		DropPercent: dropPercent,
		MinSessions: minSessions,
	}
	if updatedAt.Valid {
		at := updatedAt.Time
		out.UpdatedAt = &at
	}
	return out, nil
}

func (s *MySQLStore) SaveSubscriberAlert(ctx context.Context, settings SubscriberAlertSettings) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO app_settings (id, app_name, brand_name, subscriber_drop_enabled, subscriber_drop_percent, subscriber_drop_min_sessions)
		 VALUES (1, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE
		     subscriber_drop_enabled = VALUES(subscriber_drop_enabled),
		     subscriber_drop_percent = VALUES(subscriber_drop_percent),
		     subscriber_drop_min_sessions = VALUES(subscriber_drop_min_sessions),
		     updated_at = CURRENT_TIMESTAMP`,
		DefaultAppName,
		DefaultBrandName,
		settings.Enabled,
		settings.DropPercent,
		settings.MinSessions,
	)
	if err != nil {
		return fmt.Errorf("save subscriber alert settings: %w", err)
	}
	return nil
}

func (s *MySQLStore) GetONUMaintenance(ctx context.Context) (ONUMaintenanceSettings, error) {
	var (
		days      int
		updatedAt sql.NullTime
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT onu_auto_archive_days, updated_at FROM app_settings WHERE id = 1`,
	).Scan(&days, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ONUMaintenanceSettings{AutoArchiveDays: DefaultONUAutoArchiveDays}, nil
	}
	if err != nil {
		return ONUMaintenanceSettings{}, fmt.Errorf("get onu maintenance settings: %w", err)
	}
	if days < 0 || days > MaxONUAutoArchiveDays {
		days = DefaultONUAutoArchiveDays
	}
	out := ONUMaintenanceSettings{AutoArchiveDays: days}
	if updatedAt.Valid {
		at := updatedAt.Time
		out.UpdatedAt = &at
	}
	return out, nil
}

func (s *MySQLStore) SaveONUMaintenance(ctx context.Context, settings ONUMaintenanceSettings) error {
	days := settings.AutoArchiveDays
	if days < 0 {
		days = 0
	}
	if days > MaxONUAutoArchiveDays {
		days = MaxONUAutoArchiveDays
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO app_settings (id, app_name, brand_name, onu_auto_archive_days)
		 VALUES (1, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE
		     onu_auto_archive_days = VALUES(onu_auto_archive_days),
		     updated_at = CURRENT_TIMESTAMP`,
		DefaultAppName,
		DefaultBrandName,
		days,
	)
	if err != nil {
		return fmt.Errorf("save onu maintenance settings: %w", err)
	}
	return nil
}
