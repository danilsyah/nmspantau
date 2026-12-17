package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/appsettings"
)

type brandingSettingsView struct {
	BrandName string     `json:"brandName"`
	UpdatedAt *time.Time `json:"updatedAt"`
}

func newBrandingSettingsView(settings appsettings.Settings) brandingSettingsView {
	return brandingSettingsView{
		BrandName: settings.EffectiveBrandName(),
		UpdatedAt: settings.UpdatedAt,
	}
}

func (s *Server) getBrandingSettings(c *gin.Context) {
	if s.appSettings == nil {
		c.JSON(http.StatusOK, gin.H{"data": brandingSettingsView{BrandName: appsettings.DefaultBrandName}})
		return
	}

	settings, err := s.appSettings.Get(c.Request.Context())
	if err != nil {
		s.internalError(c, "failed to load branding settings", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": newBrandingSettingsView(settings)})
}

func (s *Server) updateBrandingSettings(c *gin.Context) {
	if s.appSettings == nil {
		writeError(c, http.StatusServiceUnavailable, "settings_unavailable", "Pengaturan nama brand belum tersedia.", nil)
		return
	}

	var input appsettings.Input
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}

	input.Normalize()
	if err := input.Validate(); err != nil {
		var validationErr *appsettings.ValidationError
		if errors.As(err, &validationErr) {
			writeError(c, http.StatusUnprocessableEntity, "validation_error", "Data nama brand tidak valid.", validationErr.Fields)
			return
		}
		s.internalError(c, "failed to validate branding settings", err)
		return
	}

	ctx := c.Request.Context()
	if err := s.appSettings.Save(ctx, appsettings.Settings{BrandName: input.BrandName}); err != nil {
		s.internalError(c, "failed to save branding settings", err)
		return
	}

	saved, err := s.appSettings.Get(ctx)
	if err != nil {
		s.internalError(c, "failed to reload branding settings", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": newBrandingSettingsView(saved)})
}
