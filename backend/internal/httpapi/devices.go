package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/device"
)

type errorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func writeError(c *gin.Context, status int, code, message string, fields map[string]string) {
	c.AbortWithStatusJSON(status, gin.H{
		"error": errorBody{Code: code, Message: message, Fields: fields},
	})
}

func (s *Server) listDevices(c *gin.Context) {
	filter := device.Filter{
		Search: strings.TrimSpace(c.Query("search")),
	}

	if rawStatus := strings.TrimSpace(c.Query("status")); rawStatus != "" {
		filter.Status = device.Status(rawStatus)
		if !filter.Status.Valid() {
			writeError(c, http.StatusBadRequest, "invalid_status", "Status perangkat tidak valid.", map[string]string{
				"status": "Gunakan online, offline, atau unknown.",
			})
			return
		}
	}

	items, err := s.devices.List(c.Request.Context(), filter)
	if err != nil {
		s.internalError(c, "failed to list devices", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (s *Server) createDevice(c *gin.Context) {
	var input device.Input
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}

	input.Normalize()
	if err := input.Validate(); err != nil {
		s.writeValidationError(c, err)
		return
	}

	created, err := s.devices.Create(c.Request.Context(), input)
	if err != nil {
		s.writeStoreError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": created})
}

func (s *Server) getDevice(c *gin.Context) {
	id, ok := parseDeviceID(c)
	if !ok {
		return
	}

	item, err := s.devices.Get(c.Request.Context(), id)
	if err != nil {
		s.writeStoreError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": item})
}

func (s *Server) updateDevice(c *gin.Context) {
	id, ok := parseDeviceID(c)
	if !ok {
		return
	}

	var input device.Input
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}

	existing, err := s.devices.Get(c.Request.Context(), id)
	if err != nil {
		s.writeStoreError(c, err)
		return
	}

	input.Normalize()
	if input.MikrotikPassword == "" {
		// The API never returns stored passwords, so an empty value from the
		// edit form means "keep the current password".
		input.MikrotikPassword = existing.MikrotikPassword
	}
	if err := input.Validate(); err != nil {
		s.writeValidationError(c, err)
		return
	}

	updated, err := s.devices.Update(c.Request.Context(), id, input)
	if err != nil {
		s.writeStoreError(c, err)
		return
	}

	s.invalidateNOCReportCache()
	c.JSON(http.StatusOK, gin.H{"data": updated})
}

func (s *Server) updateDeviceUplink(c *gin.Context) {
	id, ok := parseDeviceID(c)
	if !ok {
		return
	}

	var payload struct {
		UplinkInterface  *string  `json:"uplinkInterface"`
		UplinkInterfaces []string `json:"uplinkInterfaces"`
		Add              string   `json:"add"`
		Remove           string   `json:"remove"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}

	existing, err := s.devices.Get(c.Request.Context(), id)
	if err != nil {
		s.writeStoreError(c, err)
		return
	}

	var next []string
	switch {
	case strings.TrimSpace(payload.Add) != "":
		next = append(device.ParseUplinkInterfaces(existing.UplinkInterface), strings.TrimSpace(payload.Add))
		next = device.NormalizeUplinkSlice(next)
	case strings.TrimSpace(payload.Remove) != "":
		target := strings.ToLower(strings.TrimSpace(payload.Remove))
		for _, cur := range device.ParseUplinkInterfaces(existing.UplinkInterface) {
			if strings.ToLower(cur) != target {
				next = append(next, cur)
			}
		}
	case payload.UplinkInterfaces != nil:
		next = device.NormalizeUplinkSlice(payload.UplinkInterfaces)
	case payload.UplinkInterface != nil:
		next = device.ParseUplinkInterfaces(*payload.UplinkInterface)
	default:
		next = device.ParseUplinkInterfaces(existing.UplinkInterface)
	}

	input := device.Input{
		Name:             existing.Name,
		DeviceType:       existing.DeviceType,
		ConnectionType:   existing.ConnectionType,
		IPAddress:        existing.IPAddress,
		SNMPCommunity:    existing.SNMPCommunity,
		SNMPVersion:      existing.SNMPVersion,
		SNMPPort:         existing.SNMPPort,
		MikrotikUsername: existing.MikrotikUsername,
		MikrotikPassword: existing.MikrotikPassword,
		MikrotikPort:     existing.MikrotikPort,
		MikrotikUseTLS:   existing.MikrotikUseTLS,
		UplinkInterfaces: next,
	}
	input.Normalize()
	if err := input.Validate(); err != nil {
		s.writeValidationError(c, err)
		return
	}

	updated, err := s.devices.Update(c.Request.Context(), id, input)
	if err != nil {
		s.writeStoreError(c, err)
		return
	}

	s.invalidateNOCReportCache()
	c.JSON(http.StatusOK, gin.H{"data": updated})
}

func (s *Server) deleteDevice(c *gin.Context) {
	id, ok := parseDeviceID(c)
	if !ok {
		return
	}

	if err := s.devices.Delete(c.Request.Context(), id); err != nil {
		s.writeStoreError(c, err)
		return
	}

	s.invalidateNOCReportCache()
	c.Status(http.StatusNoContent)
}

func parseDeviceID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(c, http.StatusBadRequest, "invalid_id", "ID perangkat tidak valid.", nil)
		return 0, false
	}
	return id, true
}

func (s *Server) writeValidationError(c *gin.Context, err error) {
	var validationErr *device.ValidationError
	if errors.As(err, &validationErr) {
		writeError(c, http.StatusUnprocessableEntity, "validation_error", "Data perangkat tidak valid.", validationErr.Fields)
		return
	}
	s.internalError(c, "failed to validate device", err)
}

func (s *Server) writeStoreError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, device.ErrNotFound):
		writeError(c, http.StatusNotFound, "not_found", "Perangkat tidak ditemukan.", nil)
	default:
		s.internalError(c, "device operation failed", err)
	}
}

func (s *Server) internalError(c *gin.Context, message string, err error) {
	s.logger.Error(message, "error", err, "path", c.Request.URL.Path)
	writeError(c, http.StatusInternalServerError, "internal_error", "Terjadi kesalahan internal.", nil)
}
