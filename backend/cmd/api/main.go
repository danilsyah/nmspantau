package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"nmsjaringanku/backend/internal/alert"
	"nmsjaringanku/backend/internal/appsettings"
	"nmsjaringanku/backend/internal/config"
	"nmsjaringanku/backend/internal/database"
	"nmsjaringanku/backend/internal/device"
	"nmsjaringanku/backend/internal/httpapi"
	"nmsjaringanku/backend/internal/metrics"
	"nmsjaringanku/backend/internal/mikrotikcheck"
	"nmsjaringanku/backend/internal/ping"
	"nmsjaringanku/backend/internal/rbac"
	"nmsjaringanku/backend/internal/snmpcheck"
	"nmsjaringanku/backend/internal/tggateway"
	"nmsjaringanku/backend/internal/wagateway"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	connectCtx, cancelConnect := context.WithTimeout(ctx, 60*time.Second)
	db, err := database.Connect(connectCtx, cfg.DatabaseDSN, cfg.DBMaxOpenConns, cfg.DBMaxIdleConns)
	cancelConnect()
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer db.Close()

	if err := database.Migrate(ctx, db); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}
	logger.Info("database ready")

	rbacStore := rbac.NewMySQLStore(db)
	createdAdmin, err := rbac.EnsureDefaultAdmin(ctx, db, cfg.AdminEmail, cfg.AdminPassword, cfg.AdminName)
	if err != nil {
		return fmt.Errorf("ensure default admin: %w", err)
	}
	if createdAdmin {
		logger.Info("default admin user created", "email", cfg.AdminEmail)
		if cfg.AdminPassword == config.DefaultAdminPassword {
			logger.Warn("default admin password is in use; set ADMIN_PASSWORD before exposing the dashboard")
		}
	}

	store := device.NewMySQLStore(db)
	metricStore := metrics.NewMySQLStore(db)
	interfaceStore := metrics.NewMySQLInterfaceStore(db)
	pingStore := ping.NewMySQLStore(db)
	checker := snmpcheck.New(5 * time.Second)
	mikrotikChecker := mikrotikcheck.New(5 * time.Second)
	appSettingsStore := appsettings.NewMySQLStore(db)
	whatsappStore := wagateway.NewMySQLStore(db)
	waNotifier := alert.NewWANotifier(
		whatsappStore,
		cfg.AlertWAURL,
		cfg.AlertWAToken,
		cfg.AlertWANumbers,
		8*time.Second,
	).WithBrand(appSettingsStore)
	telegramStore := tggateway.NewMySQLStore(db)
	tgNotifier := alert.NewTelegramNotifier(
		telegramStore,
		cfg.AlertTGURL,
		cfg.AlertTGToken,
		cfg.AlertTGChatID,
		8*time.Second,
	).WithBrand(appSettingsStore)
	handler := httpapi.New(store, metricStore, interfaceStore, pingStore, db, logger, checker, mikrotikChecker).
		WithRBAC(rbacStore).
		WithSessionTTL(cfg.SessionTTL).
		WithAppSettings(appSettingsStore).
		WithWhatsApp(whatsappStore, waNotifier).
		WithTelegram(telegramStore, tgNotifier).
		Router()
	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("api listening", "addr", cfg.HTTPAddr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve http: %w", err)
	case <-ctx.Done():
		logger.Info("shutdown requested")
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancelShutdown()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}

	logger.Info("api stopped cleanly")
	return nil
}
