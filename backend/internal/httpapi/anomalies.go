package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/anomaly"
)

func (s *Server) listAnomalies(c *gin.Context) {
	filter := anomaly.Filter{
		Window:         anomaly.Window24h,
		MinTransitions: 2,
	}

	if raw := strings.TrimSpace(c.Query("window")); raw != "" {
		filter.Window = anomaly.Window(raw)
		if !filter.Window.Valid() {
			writeError(c, http.StatusBadRequest, "invalid_window", "Rentang waktu tidak valid.", map[string]string{
				"window": "Gunakan 1h, 6h, 24h, atau 7d.",
			})
			return
		}
	}

	if raw := strings.TrimSpace(c.Query("category")); raw != "" {
		filter.Category = anomaly.Category(raw)
		if !filter.Category.Valid() {
			writeError(c, http.StatusBadRequest, "invalid_category", "Kategori anomali tidak valid.", map[string]string{
				"category": "Gunakan pppoe, onu, atau interface.",
			})
			return
		}
	}

	if raw := strings.TrimSpace(c.Query("severity")); raw != "" {
		filter.Severity = anomaly.Severity(raw)
		if !filter.Severity.Valid() {
			writeError(c, http.StatusBadRequest, "invalid_severity", "Tingkat anomali tidak valid.", map[string]string{
				"severity": "Gunakan flapping, intermittent, atau unstable.",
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

	if raw := strings.TrimSpace(c.Query("minTransitions")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 2 || parsed > 100 {
			writeError(c, http.StatusBadRequest, "invalid_min_transitions", "Parameter minTransitions tidak valid.", map[string]string{
				"minTransitions": "Gunakan angka 2 hingga 100.",
			})
			return
		}
		filter.MinTransitions = parsed
	}

	if s.anomalies == nil {
		c.JSON(http.StatusOK, gin.H{"data": anomaly.Report{
			Window:      filter.Window,
			GeneratedAt: time.Now().UTC(),
			Items:       []anomaly.Item{},
		}})
		return
	}

	report, err := s.anomalies.Report(c.Request.Context(), filter)
	if err != nil {
		s.internalError(c, "failed to list anomalies", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": report})
}
