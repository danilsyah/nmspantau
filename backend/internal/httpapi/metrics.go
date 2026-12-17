package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/metrics"
)

func (s *Server) listLatestMetrics(c *gin.Context) {
	items, err := s.metrics.LatestAll(c.Request.Context())
	if err != nil {
		s.internalError(c, "failed to list latest metrics", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (s *Server) listTraffic(c *gin.Context) {
	filter, ok := parseMetricHistoryFilter(c)
	if !ok {
		return
	}

	if s.metrics == nil {
		c.JSON(http.StatusOK, gin.H{"data": []metrics.TrafficPoint{}})
		return
	}

	points, err := s.metrics.Traffic(c.Request.Context(), filter)
	if err != nil {
		s.internalError(c, "failed to load traffic history", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": points})
}

func (s *Server) getLatestDeviceMetric(c *gin.Context) {
	id, ok := parseDeviceID(c)
	if !ok {
		return
	}

	if _, err := s.devices.Get(c.Request.Context(), id); err != nil {
		s.writeStoreError(c, err)
		return
	}

	item, err := s.metrics.LatestByDevice(c.Request.Context(), id)
	if err != nil {
		s.internalError(c, "failed to load latest device metric", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": item})
}

func (s *Server) listDeviceMetrics(c *gin.Context) {
	id, ok := parseDeviceID(c)
	if !ok {
		return
	}

	filter, ok := parseMetricHistoryFilter(c)
	if !ok {
		return
	}

	if _, err := s.devices.Get(c.Request.Context(), id); err != nil {
		s.writeStoreError(c, err)
		return
	}

	items, err := s.metrics.History(c.Request.Context(), id, filter)
	if err != nil {
		s.internalError(c, "failed to query device metric history", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

func parseMetricHistoryFilter(c *gin.Context) (metrics.HistoryFilter, bool) {
	filter := metrics.HistoryFilter{
		Limit: metrics.DefaultHistoryLimit,
	}

	if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
		limit, err := strconv.Atoi(rawLimit)
		if err != nil || limit < 1 || limit > metrics.MaxHistoryLimit {
			writeError(c, http.StatusBadRequest, "invalid_limit", "Parameter limit tidak valid.", map[string]string{
				"limit": "Gunakan angka 1 hingga 1000.",
			})
			return metrics.HistoryFilter{}, false
		}
		filter.Limit = limit
	}

	if rawFrom := strings.TrimSpace(c.Query("from")); rawFrom != "" {
		parsed, err := time.Parse(time.RFC3339, rawFrom)
		if err != nil {
			writeError(c, http.StatusBadRequest, "invalid_from", "Parameter from tidak valid.", map[string]string{
				"from": "Gunakan format timestamp RFC3339.",
			})
			return metrics.HistoryFilter{}, false
		}
		utc := parsed.UTC()
		filter.From = &utc
	}

	if rawTo := strings.TrimSpace(c.Query("to")); rawTo != "" {
		parsed, err := time.Parse(time.RFC3339, rawTo)
		if err != nil {
			writeError(c, http.StatusBadRequest, "invalid_to", "Parameter to tidak valid.", map[string]string{
				"to": "Gunakan format timestamp RFC3339.",
			})
			return metrics.HistoryFilter{}, false
		}
		utc := parsed.UTC()
		filter.To = &utc
	}

	if filter.From == nil {
		duration := metrics.DefaultHistoryRange
		if rawRange := strings.TrimSpace(c.Query("range")); rawRange != "" {
			parsed, ok := parseMetricRange(rawRange)
			if !ok {
				writeError(c, http.StatusBadRequest, "invalid_range", "Parameter range tidak valid.", map[string]string{
					"range": "Gunakan durasi seperti 15m, 1h, 6h, 24h, atau 7d.",
				})
				return metrics.HistoryFilter{}, false
			}
			duration = parsed
		}

		anchor := time.Now().UTC()
		if filter.To != nil {
			anchor = *filter.To
		}
		from := anchor.Add(-duration)
		filter.From = &from
	}

	if filter.From != nil && filter.To != nil && filter.From.After(*filter.To) {
		writeError(c, http.StatusBadRequest, "invalid_time_range", "Rentang waktu tidak valid.", map[string]string{
			"from": "Waktu mulai harus lebih awal dari waktu akhir.",
		})
		return metrics.HistoryFilter{}, false
	}

	return filter, true
}

func parseMetricRange(raw string) (time.Duration, bool) {
	if strings.HasSuffix(raw, "d") {
		days, err := strconv.Atoi(strings.TrimSuffix(raw, "d"))
		if err != nil || days < 1 || days > 90 {
			return 0, false
		}
		return time.Duration(days) * 24 * time.Hour, true
	}

	parsed, err := time.ParseDuration(raw)
	if err != nil || parsed <= 0 {
		return 0, false
	}
	return parsed, true
}
