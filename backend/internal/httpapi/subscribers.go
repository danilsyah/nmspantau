package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/appsettings"
	"nmsjaringanku/backend/internal/subscribers"
)

type subscriberAlertSettingsView struct {
	Enabled     bool       `json:"enabled"`
	DropPercent int        `json:"dropPercent"`
	MinSessions int        `json:"minSessions"`
	UpdatedAt   *time.Time `json:"updatedAt"`
}

func newSubscriberAlertSettingsView(settings appsettings.SubscriberAlertSettings) subscriberAlertSettingsView {
	return subscriberAlertSettingsView{
		Enabled:     settings.Enabled,
		DropPercent: settings.DropPercent,
		MinSessions: settings.MinSessions,
		UpdatedAt:   settings.UpdatedAt,
	}
}

func (s *Server) listSubscribers(c *gin.Context) {
	filter := subscribers.Filter{
		Range: subscribers.Range1h,
	}

	if raw := strings.TrimSpace(c.Query("range")); raw != "" {
		filter.Range = subscribers.Range(raw)
		if !filter.Range.Valid() {
			writeError(c, http.StatusBadRequest, "invalid_range", "Rentang waktu tidak valid.", map[string]string{
				"range": "Gunakan 1h, 6h, atau 24h.",
			})
			return
		}
	}

	if raw := strings.TrimSpace(c.Query("service")); raw != "" {
		filter.Service = subscribers.ServiceType(raw)
		if !filter.Service.Valid() {
			writeError(c, http.StatusBadRequest, "invalid_service", "Tipe layanan tidak valid.", map[string]string{
				"service": "Gunakan pppoe atau hotspot.",
			})
			return
		}
	}

	if raw := strings.TrimSpace(c.Query("deviceId")); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed < 1 {
			writeError(c, http.StatusBadRequest, "invalid_device_id", "Parameter deviceId tidak valid.", map[string]string{
				"deviceId": "Gunakan ID perangkat yang valid.",
			})
			return
		}
		filter.DeviceID = parsed
	}

	if s.subscribers == nil {
		c.JSON(http.StatusOK, gin.H{"data": subscribers.Snapshot{
			Routers:     []subscribers.RouterStatus{},
			Sessions:    []subscribers.Session{},
			Trend:       []subscribers.TrendPoint{},
			Range:       filter.Range,
			GeneratedAt: time.Now().UTC(),
		}})
		return
	}

	snapshot, err := s.subscribers.Snapshot(c.Request.Context(), filter)
	if err != nil {
		s.internalError(c, "failed to load active subscribers", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": snapshot})
}

func (s *Server) getSubscribersSummary(c *gin.Context) {
	if s.subscribers == nil {
		c.JSON(http.StatusOK, gin.H{"data": subscribers.Summary{}})
		return
	}

	summary, err := s.subscribers.Summary(c.Request.Context())
	if err != nil {
		s.internalError(c, "failed to load subscriber summary", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": summary})
}

func (s *Server) getSubscriberAlertSettings(c *gin.Context) {
	defaults := appsettings.SubscriberAlertSettings{
		Enabled:     appsettings.DefaultSubscriberDropEnabled,
		DropPercent: appsettings.DefaultSubscriberDropPercent,
		MinSessions: appsettings.DefaultSubscriberDropMinSessions,
	}
	store, ok := s.appSettings.(appsettings.SubscriberAlertStore)
	if !ok || store == nil {
		c.JSON(http.StatusOK, gin.H{"data": newSubscriberAlertSettingsView(defaults)})
		return
	}

	settings, err := store.GetSubscriberAlert(c.Request.Context())
	if err != nil {
		s.internalError(c, "failed to load subscriber alert settings", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": newSubscriberAlertSettingsView(settings)})
}

func (s *Server) updateSubscriberAlertSettings(c *gin.Context) {
	store, ok := s.appSettings.(appsettings.SubscriberAlertStore)
	if !ok || store == nil {
		writeError(c, http.StatusServiceUnavailable, "settings_unavailable", "Pengaturan notifikasi pelanggan belum tersedia.", nil)
		return
	}

	var input appsettings.SubscriberAlertInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}

	if err := input.Validate(); err != nil {
		var validationErr *appsettings.ValidationError
		if errors.As(err, &validationErr) {
			writeError(c, http.StatusUnprocessableEntity, "validation_error", "Nilai ambang notifikasi tidak valid.", validationErr.Fields)
			return
		}
		s.internalError(c, "failed to validate subscriber alert settings", err)
		return
	}

	ctx := c.Request.Context()
	if err := store.SaveSubscriberAlert(ctx, appsettings.SubscriberAlertSettings{
		Enabled:     input.Enabled,
		DropPercent: input.DropPercent,
		MinSessions: input.MinSessions,
	}); err != nil {
		s.internalError(c, "failed to save subscriber alert settings", err)
		return
	}

	saved, err := store.GetSubscriberAlert(ctx)
	if err != nil {
		s.internalError(c, "failed to reload subscriber alert settings", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": newSubscriberAlertSettingsView(saved)})
}
