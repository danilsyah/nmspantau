package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"nmsjaringanku/backend/internal/alert"
	"nmsjaringanku/backend/internal/anomaly"
	"nmsjaringanku/backend/internal/appsettings"
	"nmsjaringanku/backend/internal/collector"
	"nmsjaringanku/backend/internal/config"
	"nmsjaringanku/backend/internal/database"
	"nmsjaringanku/backend/internal/device"
	"nmsjaringanku/backend/internal/metrics"
	"nmsjaringanku/backend/internal/nocreport"
	"nmsjaringanku/backend/internal/oltonu"
	"nmsjaringanku/backend/internal/ping"
	"nmsjaringanku/backend/internal/subscribers"
	"nmsjaringanku/backend/internal/tggateway"
	"nmsjaringanku/backend/internal/wagateway"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("collector stopped", "error", err)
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

	deviceStore := device.NewMySQLStore(db)
	metricStore := metrics.NewMySQLStore(db)
	poller := collector.NewDevicePoller(cfg.CollectorTimeout)

	var retention time.Duration
	if cfg.CollectorRetentionDays > 0 {
		retention = time.Duration(cfg.CollectorRetentionDays) * 24 * time.Hour
	}
	var interfaceRetention time.Duration
	if cfg.CollectorInterfaceRetentionDays > 0 {
		interfaceRetention = time.Duration(cfg.CollectorInterfaceRetentionDays) * 24 * time.Hour
	}

	subscriberStore := subscribers.NewMySQLStore(db)
	appSettingsStore := appsettings.NewMySQLStore(db)

	worker := collector.NewWorker(deviceStore, metricStore, poller, logger, collector.WorkerOptions{
		Interval:           cfg.CollectorInterval,
		Timeout:            cfg.CollectorTimeout,
		Concurrency:        cfg.CollectorConcurrency,
		Retention:          retention,
		InterfaceRetention: interfaceRetention,
		Interfaces:         metrics.NewMySQLInterfaceStore(db),
		Subscribers:        subscriberStore,
		OLTStore:           oltonu.NewMySQLStore(db),
		OLTPoller:          oltonu.NewSNMPPoller(cfg.OLTPollTimeout),
		OLTTimeout:         cfg.OLTPollTimeout,
		ONUMaintenance:     appSettingsStore,
	})

	var pingRetention time.Duration
	if cfg.PingRetentionDays > 0 {
		pingRetention = time.Duration(cfg.PingRetentionDays) * 24 * time.Hour
	}
	pingWorker := ping.NewWorker(deviceStore, ping.NewMySQLStore(db), nil, logger, ping.WorkerOptions{
		Interval:    cfg.PingInterval,
		Timeout:     cfg.PingTimeout,
		Count:       cfg.PingCount,
		Concurrency: cfg.PingConcurrency,
		Retention:   pingRetention,
	})
	go pingWorker.Run(ctx)

	alertStore := alert.NewMySQLStore(db)
	waNotifier := alert.NewWANotifier(
		wagateway.NewMySQLStore(db),
		cfg.AlertWAURL,
		cfg.AlertWAToken,
		cfg.AlertWANumbers,
		8*time.Second,
	).WithBrand(appSettingsStore)
	tgNotifier := alert.NewTelegramNotifier(
		tggateway.NewMySQLStore(db),
		cfg.AlertTGURL,
		cfg.AlertTGToken,
		cfg.AlertTGChatID,
		8*time.Second,
	).WithBrand(appSettingsStore)

	alertWorker := alert.NewWorker(
		alert.NewMySQLSource(db),
		alertStore,
		waNotifier,
		logger,
		alert.WorkerOptions{
			Interval:         cfg.AlertInterval,
			TelegramNotifier: tgNotifier,
			BrandReader:      appSettingsStore,
		},
	)
	go alertWorker.Run(ctx)

	anomalyWorker := alert.NewAnomalyWorker(
		anomaly.NewMySQLStore(db),
		alertStore,
		waNotifier,
		logger,
		alert.AnomalyWorkerOptions{
			Interval:         time.Minute,
			Window:           anomaly.Window6h,
			Cooldown:         time.Hour,
			TelegramNotifier: tgNotifier,
			BrandReader:      appSettingsStore,
		},
	)
	go anomalyWorker.Run(ctx)

	subscriberDropWorker := alert.NewSubscriberDropWorker(
		subscriberStore,
		alertStore,
		waNotifier,
		logger,
		alert.SubscriberDropWorkerOptions{
			Interval:         cfg.AlertInterval,
			PeakWindow:       5 * time.Minute,
			Freshness:        2 * time.Minute,
			Cooldown:         30 * time.Minute,
			SettingsReader:   appSettingsStore,
			TelegramNotifier: tgNotifier,
			BrandReader:      appSettingsStore,
		},
	)
	go subscriberDropWorker.Run(ctx)

	reportStore := nocreport.NewMySQLStore(db)
	go runRollupLoop(ctx, reportStore, logger)

	worker.Run(ctx)

	return nil
}

func runRollupLoop(ctx context.Context, store nocreport.Store, logger *slog.Logger) {
	const rollupInterval = 5 * time.Minute
	logger.Info("daily rollup worker started", "interval", rollupInterval.String(), "retention_days", nocreport.DefaultRollupRetentionDays)
	refresh := func() {
		if err := store.RefreshRollups(ctx, 2); err != nil {
			logger.Error("failed to refresh daily rollups", "error", err)
		}
		cutoff := time.Now().UTC().AddDate(0, 0, -nocreport.DefaultRollupRetentionDays)
		if err := store.PruneRollupsBefore(ctx, cutoff); err != nil {
			logger.Error("failed to prune expired daily rollups", "error", err)
		}
	}
	refresh()

	ticker := time.NewTicker(rollupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			logger.Info("daily rollup worker stopped")
			return
		case <-ticker.C:
			refresh()
		}
	}
}
