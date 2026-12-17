// Package appsettings stores general application settings such as the WiFi
// brand name displayed in alert notifications.
package appsettings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// DefaultBrandName is used in notification headers when no custom WiFi brand
// name has been saved yet.
const DefaultBrandName = "RT/RWNet"

const (
	minBrandLength = 2
	maxBrandLength = 80
)

type Settings struct {
	BrandName string
	UpdatedAt *time.Time
}

// EffectiveBrandName returns the trimmed brand name or DefaultBrandName when empty.
func (s Settings) EffectiveBrandName() string {
	if trimmed := strings.TrimSpace(s.BrandName); trimmed != "" {
		return trimmed
	}
	return DefaultBrandName
}

type Input struct {
	BrandName string `json:"brandName"`
}

func (in *Input) Normalize() {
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

	runes := len([]rune(in.BrandName))
	switch {
	case runes < minBrandLength:
		fields["brandName"] = "Nama brand WiFi minimal 2 karakter."
	case runes > maxBrandLength:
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
		`SELECT brand_name, updated_at FROM app_settings WHERE id = 1`,
	).Scan(&settings.BrandName, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Settings{BrandName: DefaultBrandName}, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("get app settings: %w", err)
	}
	settings.BrandName = settings.EffectiveBrandName()
	if updatedAt.Valid {
		at := updatedAt.Time
		settings.UpdatedAt = &at
	}
	return settings, nil
}

func (s *MySQLStore) Save(ctx context.Context, settings Settings) error {
	brand := settings.EffectiveBrandName()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO app_settings (id, brand_name) VALUES (1, ?)
		 ON DUPLICATE KEY UPDATE
		     brand_name = VALUES(brand_name),
		     updated_at = CURRENT_TIMESTAMP`,
		brand,
	)
	if err != nil {
		return fmt.Errorf("save app settings: %w", err)
	}
	return nil
}
