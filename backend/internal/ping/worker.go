package ping

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"nmsjaringanku/backend/internal/device"
)

type WorkerOptions struct {
	Interval    time.Duration
	Timeout     time.Duration
	Count       int
	Concurrency int
	Retention   time.Duration
	Targets     []Target
}

// Worker periodically measures every public target from each MikroTik device
// and stores the results for the dashboard health view.
type Worker struct {
	devices     device.Store
	store       Store
	prober      Prober
	logger      *slog.Logger
	interval    time.Duration
	timeout     time.Duration
	count       int
	concurrency int
	retention   time.Duration
	targets     []Target

	mu           sync.Mutex
	lastPrunedAt time.Time
}

func NewWorker(devices device.Store, store Store, prober Prober, logger *slog.Logger, opts WorkerOptions) *Worker {
	interval := opts.Interval
	if interval <= 0 {
		interval = DefaultInterval
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	count := opts.Count
	if count < 1 {
		count = DefaultCount
	}
	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = 4
	}
	if logger == nil {
		logger = slog.Default()
	}
	if prober == nil {
		prober = NewProber(timeout)
	}
	targets := opts.Targets
	if len(targets) == 0 {
		targets = DefaultTargets()
	}

	return &Worker{
		devices:     devices,
		store:       store,
		prober:      prober,
		logger:      logger,
		interval:    interval,
		timeout:     timeout,
		count:       count,
		concurrency: concurrency,
		retention:   opts.Retention,
		targets:     targets,
	}
}

func (w *Worker) Run(ctx context.Context) {
	w.logger.Info("ping collector started",
		"interval", w.interval.String(),
		"timeout", w.timeout.String(),
		"count", w.count,
		"targets", len(w.targets),
	)

	w.RunOnce(ctx)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			w.logger.Info("ping collector stopped")
			return
		case <-ticker.C:
			w.RunOnce(ctx)
		}
	}
}

func (w *Worker) RunOnce(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}

	items, err := w.devices.List(ctx, device.Filter{})
	if err != nil {
		w.logger.Error("failed to list devices for ping", "error", err)
		return
	}

	sem := make(chan struct{}, w.concurrency)
	var wg sync.WaitGroup
	for _, dev := range items {
		if dev.DeviceType != device.TypeRouter {
			continue
		}
		if dev.ConnectionType != device.ConnectionAPI && dev.ConnectionType != device.ConnectionHTTP {
			continue
		}
		if ctx.Err() != nil {
			break
		}

		// One goroutine per device: targets are measured sequentially so a
		// single router never receives overlapping /ping commands. The
		// semaphore still bounds how many routers are polled at once.
		wg.Add(1)
		go func(d device.Device) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			w.pollDevice(ctx, d)
		}(dev)
	}
	wg.Wait()

	w.pruneExpired(ctx)
}

func (w *Worker) pollDevice(ctx context.Context, dev device.Device) {
	for _, target := range w.targets {
		if ctx.Err() != nil {
			return
		}

		probeCtx, cancel := context.WithTimeout(ctx, w.timeout)
		result := w.prober.Probe(probeCtx, dev, target, w.count)
		cancel()

		_, err := w.store.Record(ctx, RecordInput{
			DeviceID:     dev.ID,
			Target:       target,
			RecordedAt:   time.Now().UTC(),
			Sent:         result.Sent,
			Received:     result.Received,
			AvgLatencyMS: result.AvgLatencyMS,
			MaxLatencyMS: result.MaxLatencyMS,
			Message:      result.Message,
		})
		if err != nil {
			w.logger.Error("failed to record ping check",
				"device_id", dev.ID,
				"target", target.Key,
				"error", err,
			)
			return
		}
	}
}

func (w *Worker) pruneExpired(ctx context.Context) {
	if w.retention <= 0 {
		return
	}

	now := time.Now().UTC()
	w.mu.Lock()
	shouldPrune := w.lastPrunedAt.IsZero() || now.Sub(w.lastPrunedAt) >= time.Hour
	if shouldPrune {
		w.lastPrunedAt = now
	}
	w.mu.Unlock()

	if !shouldPrune {
		return
	}

	deleted, err := w.store.PruneBefore(ctx, now.Add(-w.retention))
	if err != nil {
		w.logger.Error("failed to prune expired ping checks", "error", err)
		return
	}
	if deleted > 0 {
		w.logger.Info("pruned expired ping checks", "deleted", deleted)
	}
}
