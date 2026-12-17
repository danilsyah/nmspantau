package alert

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"nmsjaringanku/backend/internal/anomaly"
	"nmsjaringanku/backend/internal/appsettings"
)

// AnomalyHistoryReader optionally seeds recent anomaly notification timestamps
// from storage so cooldowns survive collector restarts.
type AnomalyHistoryReader interface {
	LatestAnomalyAlerts(ctx context.Context, since time.Time) (map[string]time.Time, error)
}

type AnomalyWorkerOptions struct {
	Interval         time.Duration
	Window           anomaly.Window
	Cooldown         time.Duration
	TelegramNotifier Notifier
	BrandReader      appsettings.Reader
}

type anomalyNoticeState struct {
	lastEventAt time.Time
	severity    anomaly.Severity
	notifiedAt  time.Time
}

// AnomalyWorker periodically evaluates flapping and intermittent anomalies for
// PPPoE sessions, OLT ONUs, and device interfaces, emitting deduplicated WA and
// Telegram alerts on newly detected or escalated anomalies.
type AnomalyWorker struct {
	anomalies        anomaly.Store
	store            Store
	notifier         Notifier
	telegramNotifier Notifier
	brandReader      appsettings.Reader
	interval         time.Duration
	window           anomaly.Window
	cooldown         time.Duration
	logger           *slog.Logger
	nowFn            func() time.Time

	mu          sync.Mutex
	seen        map[string]anomalyNoticeState
	initialized bool
}

func NewAnomalyWorker(anomalies anomaly.Store, store Store, notifier Notifier, logger *slog.Logger, opts AnomalyWorkerOptions) *AnomalyWorker {
	interval := opts.Interval
	if interval <= 0 {
		interval = time.Minute
	}
	window := opts.Window
	if !window.Valid() {
		window = anomaly.Window6h
	}
	cooldown := opts.Cooldown
	if cooldown <= 0 {
		cooldown = time.Hour
	}
	if logger == nil {
		logger = slog.Default()
	}
	if notifier == nil {
		notifier = NoopNotifier{}
	}
	return &AnomalyWorker{
		anomalies:        anomalies,
		store:            store,
		notifier:         notifier,
		telegramNotifier: opts.TelegramNotifier,
		brandReader:      opts.BrandReader,
		interval:         interval,
		window:           window,
		cooldown:         cooldown,
		logger:           logger,
		nowFn:            func() time.Time { return time.Now().UTC() },
		seen:             make(map[string]anomalyNoticeState),
	}
}

func (w *AnomalyWorker) Run(ctx context.Context) {
	w.logger.Info("anomaly alert worker started",
		"interval", w.interval.String(),
		"window", string(w.window),
		"cooldown", w.cooldown.String(),
	)
	w.RunOnce(ctx)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			w.logger.Info("anomaly alert worker stopped")
			return
		case <-ticker.C:
			w.RunOnce(ctx)
		}
	}
}

func (w *AnomalyWorker) RunOnce(ctx context.Context) {
	if w.anomalies == nil || ctx.Err() != nil {
		return
	}

	report, err := w.anomalies.Report(ctx, anomaly.Filter{
		Window:         w.window,
		MinTransitions: 3,
	})
	if err != nil {
		w.logger.Error("failed to evaluate anomalies", "error", err)
		return
	}

	now := w.nowFn().UTC()

	// Only intermittent and flapping items trigger anomaly notifications;
	// 2-transition "unstable" items already fired standard offline/online alerts.
	active := make([]anomaly.Item, 0, len(report.Items))
	for _, item := range report.Items {
		if item.Severity == anomaly.SeverityFlapping || item.Severity == anomaly.SeverityIntermittent {
			active = append(active, item)
		}
	}

	w.mu.Lock()
	if !w.initialized {
		var recentSent map[string]time.Time
		if reader, ok := w.store.(AnomalyHistoryReader); ok {
			if loaded, loadErr := reader.LatestAnomalyAlerts(ctx, now.Add(-w.cooldown)); loadErr == nil {
				recentSent = loaded
			}
		}
		for _, item := range active {
			key := anomalyStateKey(item)
			state := anomalyNoticeState{
				lastEventAt: item.LastEventAt,
				severity:    item.Severity,
			}
			if sentAt, ok := recentSent[key]; ok {
				state.notifiedAt = sentAt
			}
			w.seen[key] = state
		}
		w.initialized = true
		w.mu.Unlock()
		w.logger.Info("anomaly alert state initialized", "tracked", len(active))
		return
	}

	toNotify := make([]anomaly.Item, 0)
	activeKeys := make(map[string]struct{}, len(active))
	for _, item := range active {
		key := anomalyStateKey(item)
		activeKeys[key] = struct{}{}

		prev, existed := w.seen[key]
		shouldSend := false
		switch {
		case !existed:
			shouldSend = true
		case anomalySeverityRank(item.Severity) < anomalySeverityRank(prev.severity):
			// Immediate escalation from intermittent -> flapping.
			shouldSend = true
		case item.LastEventAt.After(prev.lastEventAt) && (prev.notifiedAt.IsZero() || now.Sub(prev.notifiedAt) >= w.cooldown):
			shouldSend = true
		}

		if shouldSend {
			toNotify = append(toNotify, item)
			w.seen[key] = anomalyNoticeState{
				lastEventAt: item.LastEventAt,
				severity:    item.Severity,
				notifiedAt:  now,
			}
		} else {
			prev.lastEventAt = maxTime(prev.lastEventAt, item.LastEventAt)
			w.seen[key] = prev
		}
	}

	// Evict subjects that have aged out of the window and cooldown.
	for key, state := range w.seen {
		if _, stillActive := activeKeys[key]; stillActive {
			continue
		}
		if state.notifiedAt.IsZero() || now.Sub(state.notifiedAt) >= w.cooldown {
			delete(w.seen, key)
		}
	}
	w.mu.Unlock()

	for _, item := range toNotify {
		if ctx.Err() != nil {
			return
		}
		w.deliver(ctx, item, now)
	}
}

func (w *AnomalyWorker) deliver(ctx context.Context, item anomaly.Item, now time.Time) {
	brand := resolveBrandName(ctx, w.brandReader)
	event := Event{
		DeviceID:    item.DeviceID,
		DeviceName:  item.DeviceName,
		Source:      SourceAnomaly,
		SubjectKey:  fmt.Sprintf("%s:%s", item.Category, item.SubjectKey),
		SubjectName: item.SubjectName,
		Status:      StatusAnomaly,
		Message:     BuildAnomalyMessageWithBrand(item, w.window, brand, now),
	}

	if w.store != nil {
		id, err := w.store.Record(ctx, event)
		if err != nil {
			w.logger.Error("failed to record anomaly alert", "subject", event.SubjectKey, "error", err)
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
			w.logger.Error("failed to send anomaly alert", "subject", event.SubjectKey, "error", err)
		default:
			sent = true
		}
	}
	if w.store != nil && event.ID > 0 {
		if err := w.store.MarkDelivery(ctx, event.ID, sent, errMessage, now); err != nil {
			w.logger.Error("failed to update anomaly alert delivery", "id", event.ID, "error", err)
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
			w.logger.Error("failed to send telegram anomaly alert", "subject", event.SubjectKey, "error", err)
		default:
			tgSent = true
		}
		if w.store != nil && event.ID > 0 {
			if err := w.store.MarkTelegramDelivery(ctx, event.ID, tgSent, tgErrMessage, now); err != nil {
				w.logger.Error("failed to update telegram anomaly alert delivery", "id", event.ID, "error", err)
			}
		}
	}
}

func anomalyStateKey(item anomaly.Item) string {
	return fmt.Sprintf("%d:%s:%s", item.DeviceID, item.Category, item.SubjectKey)
}

func anomalySeverityRank(severity anomaly.Severity) int {
	switch severity {
	case anomaly.SeverityFlapping:
		return 0
	case anomaly.SeverityIntermittent:
		return 1
	default:
		return 2
	}
}

func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
