package alert

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"nmsjaringanku/backend/internal/appsettings"
	"nmsjaringanku/backend/internal/subscribers"
)

const (
	defaultSubscriberPeakWindow = 5 * time.Minute
	defaultSubscriberFreshness  = 2 * time.Minute
	defaultSubscriberCooldown   = 30 * time.Minute
	subscriberRecoveryPercent   = 90
)

type SubscriberDropWorkerOptions struct {
	Interval         time.Duration
	PeakWindow       time.Duration
	Freshness        time.Duration
	Cooldown         time.Duration
	SettingsReader   appsettings.SubscriberAlertReader
	TelegramNotifier Notifier
	BrandReader      appsettings.Reader
}

type subscriberDropKey struct {
	deviceID int64
	service  subscribers.ServiceType
}

type subscriberDropState struct {
	inDrop             bool
	baselinePeak       int
	lastDropNotifiedAt time.Time
}

// SubscriberDropWorker watches per-router active PPPoE and Hotspot counts and
// emits WhatsApp/Telegram alerts when active sessions drop sharply compared to
// the 5-minute peak, plus a recovery notice when sessions return >= 90%.
type SubscriberDropWorker struct {
	subscribers      subscribers.Store
	store            Store
	notifier         Notifier
	telegramNotifier Notifier
	brandReader      appsettings.Reader
	settingsReader   appsettings.SubscriberAlertReader
	interval         time.Duration
	peakWindow       time.Duration
	freshness        time.Duration
	cooldown         time.Duration
	logger           *slog.Logger
	nowFn            func() time.Time

	mu     sync.Mutex
	states map[subscriberDropKey]subscriberDropState
}

func NewSubscriberDropWorker(
	subStore subscribers.Store,
	alertStore Store,
	notifier Notifier,
	logger *slog.Logger,
	opts SubscriberDropWorkerOptions,
) *SubscriberDropWorker {
	interval := opts.Interval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	peakWindow := opts.PeakWindow
	if peakWindow <= 0 {
		peakWindow = defaultSubscriberPeakWindow
	}
	freshness := opts.Freshness
	if freshness <= 0 {
		freshness = defaultSubscriberFreshness
	}
	cooldown := opts.Cooldown
	if cooldown <= 0 {
		cooldown = defaultSubscriberCooldown
	}
	if logger == nil {
		logger = slog.Default()
	}
	if notifier == nil {
		notifier = NoopNotifier{}
	}
	return &SubscriberDropWorker{
		subscribers:      subStore,
		store:            alertStore,
		notifier:         notifier,
		telegramNotifier: opts.TelegramNotifier,
		brandReader:      opts.BrandReader,
		settingsReader:   opts.SettingsReader,
		interval:         interval,
		peakWindow:       peakWindow,
		freshness:        freshness,
		cooldown:         cooldown,
		logger:           logger,
		nowFn:            func() time.Time { return time.Now().UTC() },
		states:           make(map[subscriberDropKey]subscriberDropState),
	}
}

func (w *SubscriberDropWorker) Run(ctx context.Context) {
	w.logger.Info("subscriber drop alert worker started",
		"interval", w.interval.String(),
		"peak_window", w.peakWindow.String(),
		"cooldown", w.cooldown.String(),
	)
	w.RunOnce(ctx)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			w.logger.Info("subscriber drop alert worker stopped")
			return
		case <-ticker.C:
			w.RunOnce(ctx)
		}
	}
}

func (w *SubscriberDropWorker) RunOnce(ctx context.Context) {
	if w.subscribers == nil || ctx.Err() != nil {
		return
	}

	settings := w.resolveSettings(ctx)
	if !settings.Enabled {
		return
	}

	candidates, err := w.subscribers.EvaluateDropCandidates(ctx, w.peakWindow, w.freshness)
	if err != nil {
		w.logger.Error("failed to evaluate subscriber drop candidates", "error", err)
		return
	}

	now := w.nowFn().UTC()
	var events []Event
	brand := ""
	loadBrand := func() string {
		if brand == "" {
			brand = resolveBrandName(ctx, w.brandReader)
		}
		return brand
	}

	w.mu.Lock()
	for _, c := range candidates {
		key := subscriberDropKey{deviceID: c.DeviceID, service: c.ServiceType}
		state := w.states[key]

		if state.inDrop {
			if state.baselinePeak > 0 && c.CurrentCount*100 >= state.baselinePeak*subscriberRecoveryPercent {
				baseline := state.baselinePeak
				state.inDrop = false
				state.baselinePeak = 0
				w.states[key] = state

				serviceLabel := subscribers.ServiceLabel(c.ServiceType)
				events = append(events, Event{
					DeviceID:    c.DeviceID,
					DeviceName:  c.DeviceName,
					Source:      SourceSubscriber,
					SubjectKey:  fmt.Sprintf("%s:drop", c.ServiceType),
					SubjectName: fmt.Sprintf("%s Aktif (%d/%d)", serviceLabel, c.CurrentCount, baseline),
					Status:      StatusOnline,
					Message: BuildSubscriberRecoveredMessageWithBrand(
						c.DeviceName, c.ServiceType, c.CurrentCount, baseline, loadBrand(), now,
					),
				})
			}
			continue
		}

		if c.PeakCount < settings.MinSessions || c.CurrentCount >= c.PeakCount {
			continue
		}
		dropPct := float64(c.PeakCount-c.CurrentCount) * 100.0 / float64(c.PeakCount)
		if dropPct < float64(settings.DropPercent) {
			continue
		}
		if !state.lastDropNotifiedAt.IsZero() && now.Sub(state.lastDropNotifiedAt) < w.cooldown {
			continue
		}

		state.inDrop = true
		state.baselinePeak = c.PeakCount
		state.lastDropNotifiedAt = now
		w.states[key] = state

		serviceLabel := subscribers.ServiceLabel(c.ServiceType)
		events = append(events, Event{
			DeviceID:    c.DeviceID,
			DeviceName:  c.DeviceName,
			Source:      SourceSubscriber,
			SubjectKey:  fmt.Sprintf("%s:drop", c.ServiceType),
			SubjectName: fmt.Sprintf("%s Aktif (%d/%d)", serviceLabel, c.CurrentCount, c.PeakCount),
			Status:      StatusOffline,
			Message: BuildSubscriberDropMessageWithBrand(
				c.DeviceName, c.ServiceType, c.CurrentCount, c.PeakCount,
				settings.DropPercent, settings.MinSessions, loadBrand(), now,
			),
		})
	}
	w.mu.Unlock()

	for _, event := range events {
		if ctx.Err() != nil {
			return
		}
		w.deliver(ctx, event, now)
	}
}

func (w *SubscriberDropWorker) resolveSettings(ctx context.Context) appsettings.SubscriberAlertSettings {
	defaults := appsettings.SubscriberAlertSettings{
		Enabled:     appsettings.DefaultSubscriberDropEnabled,
		DropPercent: appsettings.DefaultSubscriberDropPercent,
		MinSessions: appsettings.DefaultSubscriberDropMinSessions,
	}
	if w.settingsReader == nil {
		return defaults
	}
	loaded, err := w.settingsReader.GetSubscriberAlert(ctx)
	if err != nil {
		w.logger.Warn("failed to load subscriber alert settings, using defaults", "error", err)
		return defaults
	}
	return loaded
}

func (w *SubscriberDropWorker) deliver(ctx context.Context, event Event, now time.Time) {
	if w.store != nil {
		id, err := w.store.Record(ctx, event)
		if err != nil {
			w.logger.Error("failed to record subscriber drop alert", "subject", event.SubjectKey, "error", err)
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
		case err != nil:
			errMessage = err.Error()
			w.logger.Error("failed to send subscriber drop alert", "subject", event.SubjectKey, "error", err)
		default:
			sent = true
		}
	}
	if w.store != nil && event.ID > 0 {
		if err := w.store.MarkDelivery(ctx, event.ID, sent, errMessage, now); err != nil {
			w.logger.Error("failed to update subscriber drop alert delivery", "id", event.ID, "error", err)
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
			w.logger.Error("failed to send telegram subscriber drop alert", "subject", event.SubjectKey, "error", err)
		default:
			tgSent = true
		}
		if w.store != nil && event.ID > 0 {
			if err := w.store.MarkTelegramDelivery(ctx, event.ID, tgSent, tgErrMessage, now); err != nil {
				w.logger.Error("failed to update telegram subscriber drop alert delivery", "id", event.ID, "error", err)
			}
		}
	}
}
