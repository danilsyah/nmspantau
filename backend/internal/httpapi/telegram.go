package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/alert"
	"nmsjaringanku/backend/internal/tggateway"
)

type telegramSettingsView struct {
	HasToken  bool       `json:"hasToken"`
	TokenHint string     `json:"tokenHint"`
	ChatID    string     `json:"chatId"`
	Active    bool       `json:"active"`
	Enabled   bool       `json:"enabled"`
	UpdatedAt *time.Time `json:"updatedAt"`
}

func newTelegramSettingsView(settings tggateway.Settings) telegramSettingsView {
	var updatedAt *time.Time
	if settings.BotToken != "" || settings.ChatID != "" || settings.Disabled {
		updatedAt = settings.UpdatedAt
	}
	return telegramSettingsView{
		HasToken:  settings.BotToken != "",
		TokenHint: tggateway.MaskToken(settings.BotToken),
		ChatID:    settings.ChatID,
		Active:    !settings.Disabled,
		Enabled:   settings.IsActive(),
		UpdatedAt: updatedAt,
	}
}

func (s *Server) getTelegramSettings(c *gin.Context) {
	if s.telegram == nil {
		c.JSON(http.StatusOK, gin.H{"data": telegramSettingsView{Active: true}})
		return
	}

	settings, err := s.telegram.Get(c.Request.Context())
	if err != nil {
		s.internalError(c, "failed to load telegram settings", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": newTelegramSettingsView(settings)})
}

func (s *Server) updateTelegramSettings(c *gin.Context) {
	if s.telegram == nil {
		writeError(c, http.StatusServiceUnavailable, "settings_unavailable", "Pengaturan Telegram belum tersedia.", nil)
		return
	}

	var input tggateway.Input
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}

	ctx := c.Request.Context()
	existing, err := s.telegram.Get(ctx)
	if err != nil {
		s.internalError(c, "failed to load telegram settings", err)
		return
	}

	input.Normalize()
	if input.BotToken == "" {
		// Keep the stored bot token when the operator leaves the masked input empty.
		input.BotToken = existing.BotToken
	}
	if err := input.Validate(); err != nil {
		var validationErr *tggateway.ValidationError
		if errors.As(err, &validationErr) {
			writeError(c, http.StatusUnprocessableEntity, "validation_error", "Data pengaturan Telegram tidak valid.", validationErr.Fields)
			return
		}
		s.internalError(c, "failed to validate telegram settings", err)
		return
	}

	if err := s.telegram.Save(ctx, tggateway.Settings{
		Disabled: !input.IsEnabled(),
		BotToken: input.BotToken,
		ChatID:   input.ChatID,
	}); err != nil {
		s.internalError(c, "failed to save telegram settings", err)
		return
	}

	saved, err := s.telegram.Get(ctx)
	if err != nil {
		s.internalError(c, "failed to reload telegram settings", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": newTelegramSettingsView(saved)})
}

func (s *Server) testTelegramGateway(c *gin.Context) {
	if s.tgNotifier == nil {
		writeError(c, http.StatusServiceUnavailable, "settings_unavailable", "Pengaturan Telegram belum tersedia.", nil)
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	if err := s.tgNotifier.SendTest(ctx); err != nil {
		if errors.Is(err, alert.ErrNotConfigured) {
			writeError(c, http.StatusUnprocessableEntity, "telegram_not_configured", "Token bot dan Chat ID Telegram belum dikonfigurasi.", nil)
			return
		}
		s.logger.Error("failed to send telegram test", "error", err, "path", c.Request.URL.Path)
		writeError(c, http.StatusBadGateway, "telegram_send_failed", "Pesan uji Telegram gagal dikirim. Periksa token bot dan Chat ID.", nil)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": gin.H{"sent": true}})
}
