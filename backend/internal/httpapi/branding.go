package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/appsettings"
)

type brandingSettingsView struct {
	AppName   string     `json:"appName"`
	BrandName string     `json:"brandName"`
	UpdatedAt *time.Time `json:"updatedAt"`
}

func newBrandingSettingsView(settings appsettings.Settings) brandingSettingsView {
	return brandingSettingsView{
		AppName:   settings.EffectiveAppName(),
		BrandName: settings.EffectiveBrandName(),
		UpdatedAt: settings.UpdatedAt,
	}
}

// getAppName is public so the login page can show the configured application
// name before the user has a session. Only the name is exposed.
func (s *Server) getAppName(c *gin.Context) {
	name := appsettings.DefaultAppName
	if s.appSettings != nil {
		settings, err := s.appSettings.Get(c.Request.Context())
		if err == nil {
			name = settings.EffectiveAppName()
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"appName": name}})
}

func (s *Server) getBrandingSettings(c *gin.Context) {
	if s.appSettings == nil {
		c.JSON(http.StatusOK, gin.H{"data": brandingSettingsView{
			AppName:   appsettings.DefaultAppName,
			BrandName: appsettings.DefaultBrandName,
		}})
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
		writeError(c, http.StatusServiceUnavailable, "settings_unavailable", "Pengaturan aplikasi belum tersedia.", nil)
		return
	}

	var input appsettings.Input
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}

	ctx := c.Request.Context()
	current, err := s.appSettings.Get(ctx)
	if err != nil {
		s.internalError(c, "failed to load current app settings", err)
		return
	}
	// Field yang tidak dikirim mempertahankan nilai yang tersimpan, sehingga
	// nama aplikasi dan nama brand dapat diubah terpisah.
	if strings.TrimSpace(input.AppName) == "" {
		input.AppName = current.EffectiveAppName()
	}
	if strings.TrimSpace(input.BrandName) == "" {
		input.BrandName = current.EffectiveBrandName()
	}

	input.Normalize()
	if err := input.Validate(); err != nil {
		var validationErr *appsettings.ValidationError
		if errors.As(err, &validationErr) {
			writeError(c, http.StatusUnprocessableEntity, "validation_error", "Data nama aplikasi atau brand tidak valid.", validationErr.Fields)
			return
		}
		s.internalError(c, "failed to validate app settings", err)
		return
	}

	if err := s.appSettings.Save(ctx, appsettings.Settings{
		AppName:   input.AppName,
		BrandName: input.BrandName,
	}); err != nil {
		s.internalError(c, "failed to save app settings", err)
		return
	}

	saved, err := s.appSettings.Get(ctx)
	if err != nil {
		s.internalError(c, "failed to reload app settings", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": newBrandingSettingsView(saved)})
}
