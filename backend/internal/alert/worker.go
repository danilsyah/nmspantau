package alert

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strconv"
	"sync"
	"time"

	"nmsjaringanku/backend/internal/appsettings"
)

type WorkerOptions struct {
	Interval         time.Duration
	TelegramNotifier Notifier
	BrandReader      appsettings.Reader
}

type stateEntry struct {
	status string
	event  Event
}

// Worker compares the current state of every ONU and interface against its
// previous snapshot and emits one alert per online/offline transition. The
// first snapshot is only cached, so restarts never replay old transitions.
type Worker struct {
	source           Source
	store            Store
	notifier         Notifier
	telegramNotifier Notifier
	brandReader      appsettings.Reader
	interval         time.Duration
	logger           *slog.Logger

	mu          sync.Mutex
	seen        map[string]stateEntry
	initialized bool
}

func NewWorker(source Source, store Store, notifier Notifier, logger *slog.Logger, opts WorkerOptions) *Worker {
	interval := opts.Interval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}
	if notifier == nil {
		notifier = NoopNotifier{}
	}
	return &Worker{
		source:           source,
		store:            store,
		notifier:         notifier,
		telegramNotifier: opts.TelegramNotifier,
		brandReader:      opts.BrandReader,
		interval:         interval,
		logger:           logger,
		seen:             make(map[string]stateEntry),
	}
}

func (w *Worker) Run(ctx context.Context) {
	w.logger.Info("alert worker started", "interval", w.interval.String())
	w.RunOnce(ctx)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			w.logger.Info("alert worker stopped")
			return
		case <-ticker.C:
			w.RunOnce(ctx)
		}
	}
}

func (w *Worker) RunOnce(ctx context.Context) {
	if w.source == nil || ctx.Err() != nil {
		return
	}

	states, err := w.snapshot(ctx)
	if err != nil {
		w.logger.Error("failed to read alert state", "error", err)
		return
	}

	w.mu.Lock()
	previous := w.seen
	initialized := w.initialized
	// A transient "unknown" reading does not mean the subject changed state.
	// Keep its last known online/offline status so the next real reading is
	// still compared against the last alertable state.
	for key, current := range states {
		if _, alertable := alertableStatus(current.status); alertable {
			continue
		}
		if prev, exists := previous[key]; exists {
			if _, alertable := alertableStatus(prev.status); alertable {
				current.status = prev.status
				states[key] = current
			}
		}
	}
	w.seen = states
	w.initialized = true
	w.mu.Unlock()

	if !initialized {
		w.logger.Info("alert state initialized", "subjects", len(states))
		return
	}

	transitions := make([]stateEntry, 0)
	now := time.Now().UTC()
	for key, current := range states {
		prev, exists := previous[key]
		if !exists {
			continue
		}
		from, okFrom := alertableStatus(prev.status)
		to, okTo := alertableStatus(current.status)
		if okFrom && okTo && from != to {
			if current.event.Source == SourceDevice {
				if to == StatusOffline {
					if current.event.DowntimeStartedAt == nil {
						t := now
						current.event.DowntimeStartedAt = &t
					}
					// Remember downtime start inside w.seen so recovery can compute
					// exact duration even if DB columns weren't populated.
					updated := states[key]
					updated.event.DowntimeStartedAt = current.event.DowntimeStartedAt
					w.mu.Lock()
					w.seen[key] = updated
					w.mu.Unlock()
				} else if to == StatusOnline {
					if current.event.DowntimeStartedAt == nil && prev.event.DowntimeStartedAt != nil {
						current.event.DowntimeStartedAt = prev.event.DowntimeStartedAt
					}
					if current.event.DowntimeSeconds == nil && current.event.DowntimeStartedAt != nil {
						secs := uint64(0)
						if d := now.Sub(*current.event.DowntimeStartedAt); d > 0 {
							secs = uint64(d.Seconds())
						}
						current.event.DowntimeSeconds = &secs
					}
				}
			}
			if to == StatusOffline && current.event.Source == SourceONU {
				if current.event.MACAddress == "" && prev.event.MACAddress != "" {
					current.event.MACAddress = prev.event.MACAddress
				}
				if current.event.RxPowerDBm == nil && current.event.TxPowerDBm == nil &&
					(prev.event.RxPowerDBm != nil || prev.event.TxPowerDBm != nil) {
					current.event.RxPowerDBm = prev.event.RxPowerDBm
					current.event.TxPowerDBm = prev.event.TxPowerDBm
					current.event.PowerIsLastKnown = true
				}
			}
			if to == StatusOffline && current.event.Source == SourceInterface &&
				current.event.CallerID == "" && prev.event.CallerID != "" {
				current.event.CallerID = prev.event.CallerID
			}
			transitions = append(transitions, current)
		}
	}
	sort.Slice(transitions, func(i, j int) bool {
		left, right := transitions[i].event, transitions[j].event
		if left.DeviceID == right.DeviceID {
			return left.SubjectKey < right.SubjectKey
		}
		return left.DeviceID < right.DeviceID
	})

	for _, transition := range transitions {
		if ctx.Err() != nil {
			return
		}
		event := transition.event
		event.Status, _ = alertableStatus(transition.status)
		w.handle(ctx, event)
	}
}

func (w *Worker) snapshot(ctx context.Context) (map[string]stateEntry, error) {
	states := make(map[string]stateEntry)

	devices, err := w.source.CurrentDevices(ctx)
	if err != nil {
		return nil, err
	}
	for _, dev := range devices {
		key := "device:" + strconv.FormatInt(dev.DeviceID, 10)
		downStart := dev.LastOfflineAt
		if dev.Status == string(StatusOffline) && dev.StatusChangedAt != nil {
			downStart = dev.StatusChangedAt
		}
		states[key] = stateEntry{
			status: dev.Status,
			event: Event{
				DeviceID:          dev.DeviceID,
				DeviceName:        dev.DeviceName,
				DeviceType:        dev.DeviceType,
				DeviceIP:          dev.IPAddress,
				Source:            SourceDevice,
				SubjectKey:        strconv.FormatInt(dev.DeviceID, 10),
				SubjectName:       dev.DeviceName,
				DowntimeStartedAt: downStart,
				DowntimeSeconds:   dev.LastDowntimeSec,
			},
		}
	}

	onus, err := w.source.CurrentONUs(ctx)
	if err != nil {
		return nil, err
	}
	for _, onu := range onus {
		key := "onu:" + strconv.FormatInt(onu.DeviceID, 10) + ":" + onu.Key
		states[key] = stateEntry{
			status: onu.Status,
			event: Event{
				DeviceID:    onu.DeviceID,
				DeviceName:  onu.DeviceName,
				Source:      SourceONU,
				SubjectKey:  onu.Key,
				SubjectName: onu.Name,
				MACAddress:  onu.MACAddress,
				RxPowerDBm:  onu.RxPowerDBm,
				TxPowerDBm:  onu.TxPowerDBm,
			},
		}
	}

	interfaces, err := w.source.CurrentInterfaces(ctx)
	if err != nil {
		return nil, err
	}
	for _, iface := range interfaces {
		key := "interface:" + strconv.FormatInt(iface.DeviceID, 10) + ":" + iface.Name
		states[key] = stateEntry{
			status: interfaceStatus(iface.Status),
			event: Event{
				DeviceID:    iface.DeviceID,
				DeviceName:  iface.DeviceName,
				Source:      SourceInterface,
				SubjectKey:  iface.Name,
				SubjectName: iface.Name,
				CallerID:    iface.CallerID,
			},
		}
	}

	return states, nil
}

func (w *Worker) handle(ctx context.Context, event Event) {
	now := time.Now().UTC()
	brand := resolveBrandName(ctx, w.brandReader)
	event.Message = BuildMessageWithBrand(event, brand, now)

	if w.store != nil {
		id, err := w.store.Record(ctx, event)
		if err != nil {
			w.logger.Error("failed to record alert", "subject", event.SubjectKey, "error", err)
			return
		}
		event.ID = id
	}

	sent := false
	errMessage := ""
	if w.notifier != nil {
		err := w.notifier.Send(ctx, event)
		switch {
		case errors.Is(err, ErrNotConfigured):
			// The event is still recorded; delivery stays pending without a
			// failure because the gateway has not been configured yet.
		case err != nil:
			errMessage = err.Error()
			w.logger.Error("failed to send alert", "subject", event.SubjectKey, "error", err)
		default:
			sent = true
		}
	}

	if w.store != nil && event.ID > 0 {
		if err := w.store.MarkDelivery(ctx, event.ID, sent, errMessage, now); err != nil {
			w.logger.Error("failed to update alert delivery", "id", event.ID, "error", err)
		}
	}

	if w.telegramNotifier != nil {
		tgSent := false
		tgErrMessage := ""
		err := w.telegramNotifier.Send(ctx, event)
		switch {
		case errors.Is(err, ErrNotConfigured):
		case err != nil:
			tgErrMessage = err.Error()
			w.logger.Error("failed to send telegram alert", "subject", event.SubjectKey, "error", err)
		default:
			tgSent = true
		}

		if w.store != nil && event.ID > 0 {
			if err := w.store.MarkTelegramDelivery(ctx, event.ID, tgSent, tgErrMessage, now); err != nil {
				w.logger.Error("failed to update alert telegram delivery", "id", event.ID, "error", err)
			}
		}
	}
}
