package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/alert"
)

func (s *Server) listAlerts(c *gin.Context) {
	if s.alerts == nil {
		c.JSON(http.StatusOK, gin.H{"data": []alert.Event{}})
		return
	}

	filter := alert.Filter{Limit: 50}
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 200 {
			writeError(c, http.StatusBadRequest, "invalid_limit", "Parameter limit tidak valid.", map[string]string{
				"limit": "Gunakan angka 1 hingga 200.",
			})
			return
		}
		filter.Limit = parsed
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

	if raw := strings.TrimSpace(c.Query("source")); raw != "" {
		filter.Source = alert.SourceType(raw)
		if !filter.Source.Valid() {
			writeError(c, http.StatusBadRequest, "invalid_source", "Sumber alert tidak valid.", map[string]string{
				"source": "Gunakan device, onu, interface, subscriber, atau anomaly.",
			})
			return
		}
	}

	if raw := strings.TrimSpace(c.Query("status")); raw != "" {
		filter.Status = alert.Status(raw)
		if !filter.Status.Valid() {
			writeError(c, http.StatusBadRequest, "invalid_status", "Status alert tidak valid.", map[string]string{
				"status": "Gunakan online, offline, atau anomaly.",
			})
			return
		}
	}

	items, err := s.alerts.List(c.Request.Context(), filter)
	if err != nil {
		s.internalError(c, "failed to list alerts", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}
