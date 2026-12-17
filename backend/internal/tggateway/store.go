package tggateway

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Reader loads the current Telegram Bot configuration.
type Reader interface {
	Get(ctx context.Context) (Settings, error)
}

// Store reads and persists the singleton Telegram Bot configuration.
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
		`SELECT enabled, bot_token, chat_id, updated_at FROM telegram_settings WHERE id = 1`,
	).Scan(&enabled, &settings.BotToken, &settings.ChatID, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("get telegram settings: %w", err)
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
		`INSERT INTO telegram_settings (id, enabled, bot_token, chat_id) VALUES (1, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE
		     enabled = VALUES(enabled),
		     bot_token = VALUES(bot_token),
		     chat_id = VALUES(chat_id),
		     updated_at = CURRENT_TIMESTAMP`,
		enabled, settings.BotToken, settings.ChatID,
	)
	if err != nil {
		return fmt.Errorf("save telegram settings: %w", err)
	}
	return nil
}
