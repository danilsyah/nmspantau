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
	DefaultAppName   = "Jaringanku"
	DefaultBrandName = "RT/RWNet"
)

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
