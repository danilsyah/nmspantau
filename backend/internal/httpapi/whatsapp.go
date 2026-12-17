package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/alert"
	"nmsjaringanku/backend/internal/wagateway"
)

type whatsappSettingsView struct {
	HasToken  bool       `json:"hasToken"`
	TokenHint string     `json:"tokenHint"`
	GroupID   string     `json:"groupId"`
	Active    bool       `json:"active"`
	Enabled   bool       `json:"enabled"`
	UpdatedAt *time.Time `json:"updatedAt"`
}

func newWhatsAppSettingsView(settings wagateway.Settings) whatsappSettingsView {
	var updatedAt *time.Time
	if settings.Token != "" || settings.GroupID != "" || settings.Disabled {
		updatedAt = settings.UpdatedAt
	}
	return whatsappSettingsView{
		HasToken:  settings.Token != "",
		TokenHint: wagateway.MaskToken(settings.Token),
		GroupID:   settings.GroupID,
		Active:    !settings.Disabled,
		Enabled:   settings.IsActive(),
		UpdatedAt: updatedAt,
	}
}

func (s *Server) getWhatsAppSettings(c *gin.Context) {
	if s.whatsapp == nil {
		c.JSON(http.StatusOK, gin.H{"data": whatsappSettingsView{}})
		return
	}

	settings, err := s.whatsapp.Get(c.Request.Context())
	if err != nil {
		s.internalError(c, "failed to load whatsapp settings", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": newWhatsAppSettingsView(settings)})
}

func (s *Server) updateWhatsAppSettings(c *gin.Context) {
	if s.whatsapp == nil {
		writeError(c, http.StatusServiceUnavailable, "settings_unavailable", "Pengaturan WhatsApp belum tersedia.", nil)
		return
	}

	var input wagateway.Input
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}

	ctx := c.Request.Context()
	existing, err := s.whatsapp.Get(ctx)
	if err != nil {
		s.internalError(c, "failed to load whatsapp settings", err)
		return
	}

	input.Normalize()
	if input.Token == "" {
		// The API only returns a masked token, so an empty value means the
		// operator wants to keep the token that is already stored.
		input.Token = existing.Token
	}
	if err := input.Validate(); err != nil {
		var validationErr *wagateway.ValidationError
		if errors.As(err, &validationErr) {
			writeError(c, http.StatusUnprocessableEntity, "validation_error", "Data pengaturan WhatsApp tidak valid.", validationErr.Fields)
			return
		}
		s.internalError(c, "failed to validate whatsapp settings", err)
		return
	}

	if err := s.whatsapp.Save(ctx, wagateway.Settings{
		Disabled: !input.IsEnabled(),
		Token:    input.Token,
		GroupID:  input.GroupID,
	}); err != nil {
		s.internalError(c, "failed to save whatsapp settings", err)
		return
	}

	saved, err := s.whatsapp.Get(ctx)
	if err != nil {
		s.internalError(c, "failed to reload whatsapp settings", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": newWhatsAppSettingsView(saved)})
}

func (s *Server) testWhatsAppGateway(c *gin.Context) {
	if s.waNotifier == nil {
		writeError(c, http.StatusServiceUnavailable, "settings_unavailable", "Pengaturan WhatsApp belum tersedia.", nil)
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	if err := s.waNotifier.SendTest(ctx); err != nil {
		if errors.Is(err, alert.ErrNotConfigured) {
			writeError(c, http.StatusUnprocessableEntity, "whatsapp_not_configured", "Token dan ID grup WhatsApp belum dikonfigurasi.", nil)
			return
		}
		s.logger.Error("failed to send whatsapp test", "error", err, "path", c.Request.URL.Path)
		writeError(c, http.StatusBadGateway, "whatsapp_send_failed", "Pesan uji gagal dikirim. Periksa token dan ID grup.", nil)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": gin.H{"sent": true}})
}
