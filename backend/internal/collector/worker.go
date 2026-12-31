package collector

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"nmsjaringanku/backend/internal/appsettings"
	"nmsjaringanku/backend/internal/device"
	"nmsjaringanku/backend/internal/metrics"
	"nmsjaringanku/backend/internal/oltonu"
	"nmsjaringanku/backend/internal/subscribers"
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

type subscriberKey struct {
	deviceID   int64
	sessionKey string
}

type ratePair struct {
	rxBps *uint64
	txBps *uint64
}

const (
	DefaultOfflineThreshold = 3
	DefaultOLTPollInterval  = 2 * time.Minute
)

type WorkerOptions struct {
	Interval           time.Duration
	Timeout            time.Duration
	Concurrency        int
	Retention          time.Duration
	InterfaceRetention time.Duration
	Interfaces         metrics.InterfaceStore
	Subscribers        subscribers.Store
	OLTStore           oltonu.Store
	OLTPoller          oltonu.Poller
	OLTTimeout         time.Duration
	OLTPollInterval    time.Duration
	OfflineThreshold   int
	ONUMaintenance     appsettings.ONUMaintenanceReader
}

// Worker periodically polls all registered devices, computes interface
// throughput rates, stores telemetry in network_metrics, and updates device
// online/offline status.
type Worker struct {
	devices            device.Store
	metrics            metrics.Store
	interfaces         metrics.InterfaceStore
	subscribers        subscribers.Store
	oltStore           oltonu.Store
	oltPoller          oltonu.Poller
	onuMaintenance     appsettings.ONUMaintenanceReader
	poller             Poller
	logger             *slog.Logger
	interval           time.Duration
	timeout            time.Duration
	oltTimeout         time.Duration
	oltPollInterval    time.Duration
	offlineThreshold   int
	concurrency        int
	retention          time.Duration
	interfaceRetention time.Duration

	mu                     sync.Mutex
	lastCounters           map[int64]counterSnapshot
	lastInterfaceCounters  map[interfaceKey]counterSnapshot
	lastInterfaceCallerIDs map[interfaceKey]string
	lastHotspotCounters    map[subscriberKey]counterSnapshot
	oltInFlight            map[int64]bool
	lastOLTPolledAt        map[int64]time.Time
	consecutiveFails       map[int64]int
	firstFailAt            map[int64]time.Time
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
	oltPollInterval := opts.OLTPollInterval
	if oltPollInterval <= 0 {
		oltPollInterval = DefaultOLTPollInterval
	}
	offlineThreshold := opts.OfflineThreshold
	if offlineThreshold <= 0 {
		offlineThreshold = DefaultOfflineThreshold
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
		subscribers:            opts.Subscribers,
		oltStore:               opts.OLTStore,
		oltPoller:              opts.OLTPoller,
		onuMaintenance:         opts.ONUMaintenance,
		poller:                 poller,
		logger:                 logger,
		interval:               interval,
		timeout:                timeout,
		oltTimeout:             oltTimeout,
		oltPollInterval:        oltPollInterval,
		offlineThreshold:       offlineThreshold,
		concurrency:            concurrency,
		retention:              opts.Retention,
		interfaceRetention:     interfaceRetention,
		lastCounters:           make(map[int64]counterSnapshot),
		lastInterfaceCounters:  make(map[interfaceKey]counterSnapshot),
		lastInterfaceCallerIDs: make(map[interfaceKey]string),
		lastHotspotCounters:    make(map[subscriberKey]counterSnapshot),
		oltInFlight:            make(map[int64]bool),
		lastOLTPolledAt:        make(map[int64]time.Time),
		consecutiveFails:       make(map[int64]int),
		firstFailAt:            make(map[int64]time.Time),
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

	if w.subscribers != nil && ctx.Err() == nil {
		if _, err := w.subscribers.PruneStaleSessions(ctx, time.Now().UTC().Add(-subscribers.StaleThreshold)); err != nil {
			w.logger.Error("failed to prune stale subscriber sessions", "error", err)
		}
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
		pppoeRates := w.recordInterfaces(ctx, dev.ID, sample.Interfaces, recordedAt)
		if sample.SubscribersPolled && dev.DeviceType == device.TypeRouter &&
			(dev.ConnectionType == device.ConnectionAPI || dev.ConnectionType == device.ConnectionHTTP) {
			w.recordSubscribers(ctx, dev.ID, sample.Subscribers, pppoeRates, recordedAt)
		}
		if dev.DeviceType == device.TypeOLT && dev.ConnectionType == device.ConnectionSNMP {
			w.triggerOLTONUPoll(ctx, dev)
		}
	}

	if sample.Reachable {
		w.mu.Lock()
		delete(w.consecutiveFails, dev.ID)
		delete(w.firstFailAt, dev.ID)
		w.mu.Unlock()

		type uptimeMarker interface {
			MarkSeenWithUptime(ctx context.Context, id int64, seenAt time.Time, uptimeSec *uint64) error
		}
		var markErr error
		if marker, ok := w.devices.(uptimeMarker); ok {
			markErr = marker.MarkSeenWithUptime(ctx, dev.ID, recordedAt, sample.UptimeSeconds)
		} else {
			markErr = w.devices.MarkSeen(ctx, dev.ID, recordedAt)
		}
		if markErr != nil {
			w.logger.Error("failed to mark device online", "device_id", dev.ID, "error", markErr)
		}
		return
	}

	w.mu.Lock()
	w.consecutiveFails[dev.ID]++
	failCount := w.consecutiveFails[dev.ID]
	downSince, hasFirst := w.firstFailAt[dev.ID]
	if !hasFirst {
		downSince = recordedAt
		w.firstFailAt[dev.ID] = downSince
	}
	w.mu.Unlock()

	if failCount < w.offlineThreshold {
		w.logger.Debug("device poll failed (awaiting confirmation)",
			"device_id", dev.ID, "name", dev.Name,
			"consecutive_fails", failCount, "threshold", w.offlineThreshold,
			"reason", sample.Message,
		)
		return
	}

	type offlineAtMarker interface {
		MarkOfflineAt(ctx context.Context, id int64, offlineSince time.Time) error
	}
	var offErr error
	if marker, ok := w.devices.(offlineAtMarker); ok {
		offErr = marker.MarkOfflineAt(ctx, dev.ID, downSince)
	} else {
		offErr = w.devices.MarkOffline(ctx, dev.ID)
	}
	if offErr != nil {
		w.logger.Error("failed to mark device offline", "device_id", dev.ID, "error", offErr)
	}
	w.logger.Debug("device poll unreachable (confirmed offline)", "device_id", dev.ID, "name", dev.Name, "consecutive_fails", failCount, "reason", sample.Message)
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
func (w *Worker) recordInterfaces(ctx context.Context, deviceID int64, samples []InterfaceSample, recordedAt time.Time) map[string]ratePair {
	if len(samples) == 0 {
		return nil
	}

	pppoeRates := make(map[string]ratePair)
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

		if pppoeUser := pppoeUsernameFromInterface(sample.Name); pppoeUser != "" {
			pppoeRates[strings.ToLower(pppoeUser)] = ratePair{rxBps: rxBps, txBps: txBps}
		}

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

	if w.interfaces != nil {
		if err := w.interfaces.RecordBatch(ctx, inputs); err != nil {
			w.logger.Error("failed to record interface metrics", "device_id", deviceID, "error", err)
		}
	}
	return pppoeRates
}

func (w *Worker) recordSubscribers(
	ctx context.Context,
	deviceID int64,
	samples []SubscriberSample,
	pppoeRates map[string]ratePair,
	recordedAt time.Time,
) {
	if w.subscribers == nil {
		return
	}

	activeHotspotKeys := make(map[subscriberKey]struct{})
	inputs := make([]subscribers.SessionInput, 0, len(samples))

	for _, sample := range samples {
		var rxBps, txBps *uint64
		switch sample.ServiceType {
		case subscribers.ServicePPPoE:
			if rate, ok := pppoeRates[strings.ToLower(sample.Username)]; ok {
				rxBps = rate.rxBps
				txBps = rate.txBps
			}
		case subscribers.ServiceHotspot:
			key := subscriberKey{deviceID: deviceID, sessionKey: sample.SessionKey}
			activeHotspotKeys[key] = struct{}{}
			w.mu.Lock()
			prev, ok := w.lastHotspotCounters[key]
			w.lastHotspotCounters[key] = counterSnapshot{
				recordedAt:  recordedAt,
				ifInOctets:  sample.InOctets,
				ifOutOctets: sample.OutOctets,
			}
			w.mu.Unlock()
			if ok {
				rxBps = metrics.ComputeThroughputBps(prev.ifInOctets, sample.InOctets, prev.recordedAt, recordedAt)
				txBps = metrics.ComputeThroughputBps(prev.ifOutOctets, sample.OutOctets, prev.recordedAt, recordedAt)
			}
		}

		inputs = append(inputs, subscribers.SessionInput{
			ServiceType:   sample.ServiceType,
			SessionKey:    sample.SessionKey,
			Username:      sample.Username,
			IPAddress:     sample.IPAddress,
			CallerID:      sample.CallerID,
			UptimeSeconds: sample.UptimeSeconds,
			StartedAt:     recordedAt.Add(-time.Duration(sample.UptimeSeconds) * time.Second),
			RxBps:         rxBps,
			TxBps:         txBps,
		})
	}

	// Evict disconnected hotspot counter entries for this device so memory stays bounded.
	w.mu.Lock()
	for k := range w.lastHotspotCounters {
		if k.deviceID == deviceID {
			if _, stillActive := activeHotspotKeys[k]; !stillActive {
				delete(w.lastHotspotCounters, k)
			}
		}
	}
	w.mu.Unlock()

	if err := w.subscribers.SyncDevice(ctx, deviceID, recordedAt, inputs); err != nil {
		w.logger.Error("failed to sync subscriber sessions", "device_id", deviceID, "error", err)
	}
}

func (w *Worker) triggerOLTONUPoll(ctx context.Context, dev device.Device) {
	if w.oltStore == nil || w.oltPoller == nil || ctx.Err() != nil {
		return
	}

	now := time.Now().UTC()
	w.mu.Lock()
	if w.oltInFlight[dev.ID] {
		w.mu.Unlock()
		return
	}
	if last, ok := w.lastOLTPolledAt[dev.ID]; ok && now.Sub(last) < w.oltPollInterval {
		w.mu.Unlock()
		return
	}
	w.oltInFlight[dev.ID] = true
	w.lastOLTPolledAt[dev.ID] = now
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
		now := time.Now().UTC()
		if err := w.oltStore.SyncDeviceONUs(pollCtx, dev.ID, polled, now); err != nil {
			w.logger.Error("failed to sync OLT ONUs", "device_id", dev.ID, "name", dev.Name, "error", err)
			return
		}
		autoArchiveDays := appsettings.DefaultONUAutoArchiveDays
		if w.onuMaintenance != nil {
			if cfg, cfgErr := w.onuMaintenance.GetONUMaintenance(pollCtx); cfgErr == nil {
				autoArchiveDays = cfg.AutoArchiveDays
			}
		}
		if autoArchiveDays > 0 {
			if archived, archErr := w.oltStore.AutoArchiveStaleOffline(pollCtx, autoArchiveDays, now); archErr != nil {
				w.logger.Warn("failed to auto-archive stale offline ONUs", "device_id", dev.ID, "error", archErr)
			} else if archived > 0 {
				w.logger.Info("auto-archived stale offline ONUs", "device_id", dev.ID, "count", archived, "threshold_days", autoArchiveDays)
			}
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
		if w.subscribers != nil {
			if subDeleted, subErr := w.subscribers.PruneCountsBefore(ctx, cutoff); subErr != nil {
				w.logger.Error("failed to prune expired subscriber counts", "error", subErr)
			} else if subDeleted > 0 {
				w.logger.Info("pruned expired subscriber counts", "deleted", subDeleted)
			}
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
