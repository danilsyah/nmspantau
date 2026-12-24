package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/device"
	"nmsjaringanku/backend/internal/oltonu"
)

type updateONUAliasRequest struct {
	Alias string `json:"alias"`
}

func (s *Server) listAllONUs(c *gin.Context) {
	filter, ok := parseONUFilter(c, true)
	if !ok {
		return
	}

	items, summary, err := s.oltonus.ListAll(c.Request.Context(), filter)
	if err != nil {
		s.internalError(c, "failed to list olt onus", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":    items,
		"summary": summary,
	})
}

func (s *Server) listDeviceONUs(c *gin.Context) {
	id, ok := parseDeviceID(c)
	if !ok {
		return
	}

	dev, err := s.devices.Get(c.Request.Context(), id)
	if err != nil {
		s.writeStoreError(c, err)
		return
	}
	if dev.DeviceType != device.TypeOLT {
		writeError(c, http.StatusBadRequest, "not_an_olt", "Perangkat ini bukan OLT.", nil)
		return
	}

	filter, ok := parseONUFilter(c, false)
	if !ok {
		return
	}

	items, summary, err := s.oltonus.ListByDevice(c.Request.Context(), id, filter)
	if err != nil {
		s.internalError(c, "failed to list device onus", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":    items,
		"summary": summary,
	})
}

func (s *Server) syncDeviceONUs(c *gin.Context) {
	id, ok := parseDeviceID(c)
	if !ok {
		return
	}

	dev, err := s.devices.Get(c.Request.Context(), id)
	if err != nil {
		s.writeStoreError(c, err)
		return
	}
	if dev.DeviceType != device.TypeOLT {
		writeError(c, http.StatusBadRequest, "not_an_olt", "Perangkat ini bukan OLT.", nil)
		return
	}

	pollCtx, cancel := context.WithTimeout(c.Request.Context(), 45*time.Second)
	defer cancel()

	polled, err := s.oltPoller.PollONUs(pollCtx, dev)
	if err != nil {
		writeError(c, http.StatusBadGateway, "olt_poll_failed", "Gagal mengambil data ONU dari OLT: "+err.Error(), nil)
		return
	}

	if err := s.oltonus.SyncDeviceONUs(pollCtx, id, polled, time.Now().UTC()); err != nil {
		s.internalError(c, "failed to save polled onus", err)
		return
	}
	s.invalidateNOCReportCache()

	items, summary, err := s.oltonus.ListByDevice(c.Request.Context(), id, oltonu.Filter{})
	if err != nil {
		s.internalError(c, "failed to load synced onus", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":    items,
		"summary": summary,
	})
}

func (s *Server) updateONUAlias(c *gin.Context) {
	deviceID, ok := parseDeviceID(c)
	if !ok {
		return
	}

	onuID, err := strconv.ParseInt(c.Param("onuId"), 10, 64)
	if err != nil || onuID < 1 {
		writeError(c, http.StatusBadRequest, "invalid_onu_id", "ID ONU tidak valid.", nil)
		return
	}

	var req updateONUAliasRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}

	alias := strings.TrimSpace(req.Alias)
	if len([]rune(alias)) > 190 {
		writeError(c, http.StatusUnprocessableEntity, "validation_error", "Nama alias terlalu panjang.", map[string]string{
			"alias": "Nama alias maksimal 190 karakter.",
		})
		return
	}

	updated, err := s.oltonus.UpdateAlias(c.Request.Context(), deviceID, onuID, alias)
	if err != nil {
		if errors.Is(err, oltonu.ErrNotFound) {
			writeError(c, http.StatusNotFound, "not_found", "ONU tidak ditemukan.", nil)
			return
		}
		s.internalError(c, "failed to update onu alias", err)
		return
	}
	s.invalidateNOCReportCache()

	c.JSON(http.StatusOK, gin.H{"data": updated})
}

func parseONUFilter(c *gin.Context, allowDeviceID bool) (oltonu.Filter, bool) {
	filter := oltonu.Filter{
		PONPort: strings.TrimSpace(c.Query("ponPort")),
		Search:  strings.TrimSpace(c.Query("search")),
	}

	if rawStatus := strings.TrimSpace(c.Query("status")); rawStatus != "" {
		filter.Status = oltonu.Status(rawStatus)
		if !filter.Status.Valid() {
			writeError(c, http.StatusBadRequest, "invalid_status", "Status ONU tidak valid.", map[string]string{
				"status": "Gunakan online, offline, atau unknown.",
			})
			return oltonu.Filter{}, false
		}
	}

	if allowDeviceID {
		if rawDeviceID := strings.TrimSpace(c.Query("deviceId")); rawDeviceID != "" {
			deviceID, err := strconv.ParseInt(rawDeviceID, 10, 64)
			if err != nil || deviceID < 1 {
				writeError(c, http.StatusBadRequest, "invalid_device_id", "Parameter deviceId tidak valid.", map[string]string{
					"deviceId": "Gunakan ID perangkat OLT yang valid.",
				})
				return oltonu.Filter{}, false
			}
			filter.DeviceID = deviceID
		}
	}

	return filter, true
}
