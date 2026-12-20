package collector

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"nmsjaringanku/backend/internal/device"
	"nmsjaringanku/backend/internal/metrics"
	"nmsjaringanku/backend/internal/oltonu"
)

type counterSnapshot struct {
	recordedAt  time.Time
	ifInOctets  *uint64
	ifOutOctets *uint64
}

type interfaceKey struct {
	deviceID int64
	name     string
}

type WorkerOptions struct {
	Interval           time.Duration
	Timeout            time.Duration
	Concurrency        int
	Retention          time.Duration
	InterfaceRetention time.Duration
	Interfaces         metrics.InterfaceStore
	OLTStore           oltonu.Store
	OLTPoller          oltonu.Poller
	OLTTimeout         time.Duration
}

// Worker periodically polls all registered devices, computes interface
// throughput rates, stores telemetry in network_metrics, and updates device
// online/offline status.
type Worker struct {
	devices     device.Store
	metrics     metrics.Store
	interfaces  metrics.InterfaceStore
	oltStore    oltonu.Store
	oltPoller   oltonu.Poller
	poller      Poller
	logger      *slog.Logger
	interval    time.Duration
	timeout     time.Duration
	oltTimeout  time.Duration
	concurrency        int
	retention          time.Duration
	interfaceRetention time.Duration

	mu                     sync.Mutex
	lastCounters           map[int64]counterSnapshot
	lastInterfaceCounters  map[interfaceKey]counterSnapshot
	lastInterfaceCallerIDs map[interfaceKey]string
	oltInFlight            map[int64]bool
	lastPrunedAt           time.Time
}

func NewWorker(devices device.Store, metricStore metrics.Store, poller Poller, logger *slog.Logger, opts WorkerOptions) *Worker {
	interval := opts.Interval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	oltTimeout := opts.OLTTimeout
	if oltTimeout <= 0 {
		oltTimeout = 40 * time.Second
	}
	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = 8
	}
	if logger == nil {
		logger = slog.Default()
	}
	if poller == nil {
		poller = NewDevicePoller(timeout)
	}

	interfaceRetention := opts.InterfaceRetention
	if interfaceRetention <= 0 {
		interfaceRetention = opts.Retention
	}

	return &Worker{
		devices:                devices,
		metrics:                metricStore,
		interfaces:             opts.Interfaces,
		oltStore:               opts.OLTStore,
		oltPoller:              opts.OLTPoller,
		poller:                 poller,
		logger:                 logger,
		interval:               interval,
		timeout:                timeout,
		oltTimeout:             oltTimeout,
		concurrency:            concurrency,
		retention:              opts.Retention,
		interfaceRetention:     interfaceRetention,
		lastCounters:           make(map[int64]counterSnapshot),
		lastInterfaceCounters:  make(map[interfaceKey]counterSnapshot),
		lastInterfaceCallerIDs: make(map[interfaceKey]string),
		oltInFlight:            make(map[int64]bool),
	}
}

func (w *Worker) Run(ctx context.Context) {
	w.logger.Info("collector started",
		"interval", w.interval.String(),
		"timeout", w.timeout.String(),
		"concurrency", w.concurrency,
		"retention", w.retention.String(),
		"interface_retention", w.interfaceRetention.String(),
	)

	w.RunOnce(ctx)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			w.logger.Info("collector stopped")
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
		w.logger.Error("failed to list devices for polling", "error", err)
		return
	}

	if len(items) > 0 {
		sem := make(chan struct{}, w.concurrency)
		var wg sync.WaitGroup

		for _, dev := range items {
			if ctx.Err() != nil {
				break
			}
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
	}

	w.pruneExpired(ctx)
}

func (w *Worker) pollDevice(ctx context.Context, dev device.Device) {
	pollCtx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()

	sample := w.poller.Poll(pollCtx, dev)
	recordedAt := sample.RecordedAt
	if recordedAt.IsZero() {
		recordedAt = time.Now().UTC()
	}

	var rxBps, txBps *uint64
	if sample.Reachable && (sample.IfInOctets != nil || sample.IfOutOctets != nil) {
		prev := w.previousCounter(ctx, dev.ID)
		if prev != nil {
			rxBps = metrics.ComputeThroughputBps(prev.ifInOctets, sample.IfInOctets, prev.recordedAt, recordedAt)
			txBps = metrics.ComputeThroughputBps(prev.ifOutOctets, sample.IfOutOctets, prev.recordedAt, recordedAt)
		}
		w.saveCounter(dev.ID, counterSnapshot{
			recordedAt:  recordedAt,
			ifInOctets:  sample.IfInOctets,
			ifOutOctets: sample.IfOutOctets,
		})
	}

	_, err := w.metrics.Record(ctx, metrics.RecordInput{
		DeviceID:    dev.ID,
		RecordedAt:  recordedAt,
		Reachable:   sample.Reachable,
		LatencyMS:   sample.LatencyMS,
		CPUUsage:    sample.CPUUsage,
		MemUsage:    sample.MemUsage,
		IfInOctets:  sample.IfInOctets,
		IfOutOctets: sample.IfOutOctets,
		RxBps:       rxBps,
		TxBps:       txBps,
		PacketLoss:  sample.PacketLoss,
	})
	if err != nil {
		w.logger.Error("failed to record metric", "device_id", dev.ID, "name", dev.Name, "error", err)
		return
	}

	if sample.Reachable {
		w.recordInterfaces(ctx, dev.ID, sample.Interfaces, recordedAt)
		if dev.DeviceType == device.TypeOLT && dev.ConnectionType == device.ConnectionSNMP {
			w.triggerOLTONUPoll(ctx, dev)
		}
	}

	if sample.Reachable {
		if err := w.devices.MarkSeen(ctx, dev.ID, recordedAt); err != nil {
			w.logger.Error("failed to mark device online", "device_id", dev.ID, "error", err)
		}
		return
	}

	if err := w.devices.MarkOffline(ctx, dev.ID); err != nil {
		w.logger.Error("failed to mark device offline", "device_id", dev.ID, "error", err)
	}
	w.logger.Debug("device poll unreachable", "device_id", dev.ID, "name", dev.Name, "reason", sample.Message)
}

func (w *Worker) previousCounter(ctx context.Context, deviceID int64) *counterSnapshot {
	w.mu.Lock()
	snap, ok := w.lastCounters[deviceID]
	w.mu.Unlock()
	if ok {
		return &snap
	}

	latest, err := w.metrics.LatestByDevice(ctx, deviceID)
	if err != nil || latest == nil {
		return nil
	}
	if latest.IfInOctets == nil && latest.IfOutOctets == nil {
		return nil
	}

	loaded := counterSnapshot{
		recordedAt:  latest.RecordedAt,
		ifInOctets:  latest.IfInOctets,
		ifOutOctets: latest.IfOutOctets,
	}
	w.saveCounter(deviceID, loaded)
	return &loaded
}

func (w *Worker) saveCounter(deviceID int64, snap counterSnapshot) {
	w.mu.Lock()
	w.lastCounters[deviceID] = snap
	w.mu.Unlock()
}

// recordInterfaces stores one counter row per interface so the UI can chart a
// single port instead of only the device-wide aggregate. Rates are derived
// from the previous sample of the same interface, keyed by device and name.
func (w *Worker) recordInterfaces(ctx context.Context, deviceID int64, samples []InterfaceSample, recordedAt time.Time) {
	if w.interfaces == nil || len(samples) == 0 {
		return
	}

	inputs := make([]metrics.InterfaceRecordInput, 0, len(samples))
	for _, sample := range samples {
		if sample.Name == "" {
			continue
		}
		key := interfaceKey{deviceID: deviceID, name: sample.Name}
		var rxBps, txBps *uint64
		callerID := sample.CallerID
		w.mu.Lock()
		previous, ok := w.lastInterfaceCounters[key]
		if callerID != "" {
			w.lastInterfaceCallerIDs[key] = callerID
		} else if cached, hasCached := w.lastInterfaceCallerIDs[key]; hasCached {
			callerID = cached
		}
		w.mu.Unlock()
		if ok {
			rxBps = metrics.ComputeThroughputBps(previous.ifInOctets, sample.InOctets, previous.recordedAt, recordedAt)
			txBps = metrics.ComputeThroughputBps(previous.ifOutOctets, sample.OutOctets, previous.recordedAt, recordedAt)
		}
		w.mu.Lock()
		w.lastInterfaceCounters[key] = counterSnapshot{
			recordedAt:  recordedAt,
			ifInOctets:  sample.InOctets,
			ifOutOctets: sample.OutOctets,
		}
		w.mu.Unlock()

		inputs = append(inputs, metrics.InterfaceRecordInput{
			DeviceID:   deviceID,
			Name:       sample.Name,
			RecordedAt: recordedAt,
			InOctets:   sample.InOctets,
			OutOctets:  sample.OutOctets,
			RxBps:      rxBps,
			TxBps:      txBps,
			Status:     sample.Status,
			CallerID:   callerID,
		})
	}

	if err := w.interfaces.RecordBatch(ctx, inputs); err != nil {
		w.logger.Error("failed to record interface metrics", "device_id", deviceID, "error", err)
	}
}

func (w *Worker) triggerOLTONUPoll(ctx context.Context, dev device.Device) {
	if w.oltStore == nil || w.oltPoller == nil || ctx.Err() != nil {
		return
	}

	w.mu.Lock()
	if w.oltInFlight[dev.ID] {
		w.mu.Unlock()
		return
	}
	w.oltInFlight[dev.ID] = true
	w.mu.Unlock()

	go func() {
		defer func() {
			w.mu.Lock()
			delete(w.oltInFlight, dev.ID)
			w.mu.Unlock()
		}()

		pollCtx, cancel := context.WithTimeout(ctx, w.oltTimeout)
		defer cancel()

		polled, err := w.oltPoller.PollONUs(pollCtx, dev)
		if err != nil {
			w.logger.Warn("failed to poll OLT ONUs", "device_id", dev.ID, "name", dev.Name, "error", err)
			return
		}
		if err := w.oltStore.SyncDeviceONUs(pollCtx, dev.ID, polled, time.Now().UTC()); err != nil {
			w.logger.Error("failed to sync OLT ONUs", "device_id", dev.ID, "name", dev.Name, "error", err)
			return
		}
		w.logger.Debug("synced OLT ONUs", "device_id", dev.ID, "name", dev.Name, "count", len(polled))
	}()
}

func (w *Worker) pruneExpired(ctx context.Context) {
	if w.retention <= 0 && w.interfaceRetention <= 0 {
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

	if w.retention > 0 {
		cutoff := now.Add(-w.retention)
		deleted, err := w.metrics.PruneBefore(ctx, cutoff)
		if err != nil {
			w.logger.Error("failed to prune expired metrics", "error", err)
		}
		if deleted > 0 {
			w.logger.Info("pruned expired metrics", "deleted", deleted)
		}
	}

	if w.interfaces == nil || w.interfaceRetention <= 0 {
		return
	}
	interfaceCutoff := now.Add(-w.interfaceRetention)
	deleted, err := w.interfaces.PruneBefore(ctx, interfaceCutoff)
	if err != nil {
		w.logger.Error("failed to prune expired interface metrics", "error", err)
		return
	}
	if deleted > 0 {
		w.logger.Info("pruned expired interface metrics", "deleted", deleted)
	}
}
