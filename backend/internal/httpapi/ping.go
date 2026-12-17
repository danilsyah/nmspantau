package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/ping"
)

func (s *Server) listPingHealth(c *gin.Context) {
	checks, err := s.latestPingChecks(c.Request.Context())
	if err != nil {
		s.internalError(c, "failed to load ping checks", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": ping.BuildHealth(ping.DefaultTargets(), checks)})
}

// listDevicePingHealth exposes the same health calculation without merging
// results from different routers.
func (s *Server) listDevicePingHealth(c *gin.Context) {
	checks, err := s.latestPingChecks(c.Request.Context())
	if err != nil {
		s.internalError(c, "failed to load ping checks", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": ping.BuildDeviceHealth(ping.DefaultTargets(), checks)})
}

func (s *Server) listPingChecks(c *gin.Context) {
	checks, err := s.latestPingChecks(c.Request.Context())
	if err != nil {
		s.internalError(c, "failed to load ping checks", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": checks})
}

func (s *Server) latestPingChecks(ctx context.Context) ([]ping.Check, error) {
	if s.pings == nil {
		return []ping.Check{}, nil
	}
	return s.pings.LatestAll(ctx)
}

func (s *Server) listDevicePingChecks(c *gin.Context) {
	id, ok := parseDeviceID(c)
	if !ok {
		return
	}

	filter, ok := parsePingHistoryFilter(c)
	if !ok {
		return
	}

	if _, err := s.devices.Get(c.Request.Context(), id); err != nil {
		s.writeStoreError(c, err)
		return
	}

	if s.pings == nil {
		c.JSON(http.StatusOK, gin.H{"data": []ping.Check{}})
		return
	}

	items, err := s.pings.History(c.Request.Context(), id, filter)
	if err != nil {
		s.internalError(c, "failed to query ping history", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

func parsePingHistoryFilter(c *gin.Context) (ping.HistoryFilter, bool) {
	filter := ping.HistoryFilter{Limit: ping.DefaultHistoryLimit}

	if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
		limit, err := strconv.Atoi(rawLimit)
		if err != nil || limit < 1 || limit > ping.MaxHistoryLimit {
			writeError(c, http.StatusBadRequest, "invalid_limit", "Parameter limit tidak valid.", map[string]string{
				"limit": "Gunakan angka 1 hingga 1000.",
			})
			return ping.HistoryFilter{}, false
		}
		filter.Limit = limit
	}

	if rawFrom := strings.TrimSpace(c.Query("from")); rawFrom != "" {
		parsed, err := time.Parse(time.RFC3339, rawFrom)
		if err != nil {
			writeError(c, http.StatusBadRequest, "invalid_from", "Parameter from tidak valid.", map[string]string{
				"from": "Gunakan format timestamp RFC3339.",
			})
			return ping.HistoryFilter{}, false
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
			return ping.HistoryFilter{}, false
		}
		utc := parsed.UTC()
		filter.To = &utc
	}

	if filter.From == nil {
		duration, ok := parseMetricRange(strings.TrimSpace(c.Query("range")))
		if !ok {
			if strings.TrimSpace(c.Query("range")) != "" {
				writeError(c, http.StatusBadRequest, "invalid_range", "Parameter range tidak valid.", map[string]string{
					"range": "Gunakan durasi seperti 15m, 1h, 6h, 24h, atau 7d.",
				})
				return ping.HistoryFilter{}, false
			}
			duration = time.Hour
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
		return ping.HistoryFilter{}, false
	}

	return filter, true
}
