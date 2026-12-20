package config

import (
	"errors"
	"os"
	"strconv"
	"time"
)

const (
	DefaultAdminEmail    = "admin@jaringanku.local"
	DefaultAdminPassword = "admin123"
)

type Config struct {
	HTTPAddr               string
	DatabaseDSN            string
	ShutdownTimeout        time.Duration
	DBMaxOpenConns         int
	DBMaxIdleConns         int
	CollectorInterval      time.Duration
	CollectorTimeout       time.Duration
	CollectorConcurrency            int
	CollectorRetentionDays          int
	CollectorInterfaceRetentionDays int
	PingInterval           time.Duration
	PingTimeout            time.Duration
	PingCount              int
	PingConcurrency        int
	PingRetentionDays      int
	OLTPollTimeout         time.Duration

	AlertInterval  time.Duration
	AlertWAURL     string
	AlertWAToken   string
	AlertWANumbers string
	AlertTGURL     string
	AlertTGToken   string
	AlertTGChatID  string

	SessionTTL    time.Duration
	AdminEmail    string
	AdminPassword string
	AdminName     string
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:               env("HTTP_ADDR", ":8080"),
		DatabaseDSN:            os.Getenv("DATABASE_DSN"),
		ShutdownTimeout:        10 * time.Second,
		DBMaxOpenConns:         envInt("DB_MAX_OPEN_CONNS", 10),
		DBMaxIdleConns:         envInt("DB_MAX_IDLE_CONNS", 5),
		CollectorInterval:      envDuration("COLLECTOR_INTERVAL", 30*time.Second),
		CollectorTimeout:       envDuration("COLLECTOR_TIMEOUT", 5*time.Second),
		CollectorConcurrency:            envInt("COLLECTOR_CONCURRENCY", 8),
		CollectorRetentionDays:          envInt("COLLECTOR_RETENTION_DAYS", 7),
		CollectorInterfaceRetentionDays: envInt("COLLECTOR_INTERFACE_RETENTION_DAYS", 2),
		PingInterval:           envDuration("PING_INTERVAL", 2*time.Minute),
		PingTimeout:            envDuration("PING_TIMEOUT", 10*time.Second),
		PingCount:              envInt("PING_COUNT", 5),
		PingConcurrency:        envInt("PING_CONCURRENCY", 4),
		PingRetentionDays:      envInt("PING_RETENTION_DAYS", 7),
		OLTPollTimeout:         envDuration("OLT_POLL_TIMEOUT", 40*time.Second),
		AlertInterval:          envDuration("ALERT_INTERVAL", 30*time.Second),
		AlertWAURL:             env("ALERT_WA_URL", "https://api.fonnte.com/send"),
		AlertWAToken:           os.Getenv("ALERT_WA_TOKEN"),
		AlertWANumbers:         os.Getenv("ALERT_WA_NUMBERS"),
		AlertTGURL:             env("ALERT_TG_URL", "https://api.telegram.org"),
		AlertTGToken:           os.Getenv("ALERT_TG_TOKEN"),
		AlertTGChatID:          os.Getenv("ALERT_TG_CHAT_ID"),
		SessionTTL:             envDuration("SESSION_TTL", 7*24*time.Hour),
		AdminEmail:             env("ADMIN_EMAIL", DefaultAdminEmail),
		AdminPassword:          env("ADMIN_PASSWORD", DefaultAdminPassword),
		AdminName:              env("ADMIN_NAME", "Administrator"),
	}

	if cfg.DatabaseDSN == "" {
		return Config{}, errors.New("DATABASE_DSN is required")
	}

	return cfg, nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 {
		return fallback
	}
	return parsed
}

func envDuration(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
