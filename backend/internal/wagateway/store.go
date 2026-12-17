package wagateway

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Reader loads the current gateway configuration. Notifiers and handlers can
// depend on this narrower interface.
type Reader interface {
	Get(ctx context.Context) (Settings, error)
}

// Store reads and persists the singleton gateway configuration.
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
		enabled   bool
		updatedAt sql.NullTime
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT enabled, token, group_id, updated_at FROM whatsapp_settings WHERE id = 1`,
	).Scan(&enabled, &settings.Token, &settings.GroupID, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("get whatsapp settings: %w", err)
	}
	settings.Disabled = !enabled
	if updatedAt.Valid {
		at := updatedAt.Time
		settings.UpdatedAt = &at
	}
	return settings, nil
}

func (s *MySQLStore) Save(ctx context.Context, settings Settings) error {
	enabled := 1
	if settings.Disabled {
		enabled = 0
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO whatsapp_settings (id, enabled, token, group_id) VALUES (1, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE
		     enabled = VALUES(enabled),
		     token = VALUES(token),
		     group_id = VALUES(group_id),
		     updated_at = CURRENT_TIMESTAMP`,
		enabled, settings.Token, settings.GroupID,
	)
	if err != nil {
		return fmt.Errorf("save whatsapp settings: %w", err)
	}
	return nil
}
