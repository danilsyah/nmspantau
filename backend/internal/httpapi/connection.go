package httpapi

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/device"
	"nmsjaringanku/backend/internal/mikrotikcheck"
	"nmsjaringanku/backend/internal/snmpcheck"
)

type testConnectionInput struct {
	ConnectionType   string `json:"connectionType"`
	IPAddress        string `json:"ipAddress"`
	SNMPCommunity    string `json:"snmpCommunity"`
	SNMPVersion      string `json:"snmpVersion"`
	SNMPPort         int    `json:"snmpPort"`
	MikrotikUsername string `json:"mikrotikUsername"`
	MikrotikPassword string `json:"mikrotikPassword"`
	MikrotikPort     int    `json:"mikrotikPort"`
	MikrotikUseTLS   *bool  `json:"mikrotikUseTls"`
}

// testDeviceConnection probes a device with the configured protocol. The
// request body is optional; any provided fields override the stored device
// configuration so an operator can test edits before saving.
func (s *Server) testDeviceConnection(c *gin.Context) {
	id, ok := parseDeviceID(c)
	if !ok {
		return
	}

	item, err := s.devices.Get(c.Request.Context(), id)
	if err != nil {
		s.writeStoreError(c, err)
		return
	}

	var input testConnectionInput
	if c.Request.Body != nil && c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&input); err != nil && !errors.Is(err, io.EOF) {
			writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
			return
		}
	}

	connectionType := device.ConnectionType(strings.ToLower(strings.TrimSpace(input.ConnectionType)))
	if connectionType == "" {
		connectionType = item.ConnectionType
	}
	if connectionType == "" {
		connectionType = device.ConnectionSNMP
	}
	if !connectionType.Valid() {
		writeError(c, http.StatusUnprocessableEntity, "validation_error", "Data uji koneksi tidak valid.", map[string]string{
			"connectionType": "Gunakan snmp, api, atau http.",
		})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()

	if connectionType == device.ConnectionSNMP {
		s.testSNMPConnection(c, ctx, item, input)
		return
	}
	s.testMikrotikConnection(c, ctx, item, input, connectionType)
}

func (s *Server) testSNMPConnection(c *gin.Context, ctx context.Context, item device.Device, input testConnectionInput) {
	target := snmpcheck.Target{
		Host:      strings.TrimSpace(input.IPAddress),
		Port:      input.SNMPPort,
		Community: strings.TrimSpace(input.SNMPCommunity),
		Version:   strings.TrimSpace(input.SNMPVersion),
	}
	if target.Host == "" {
		target.Host = item.IPAddress
	}
	if target.Port == 0 {
		target.Port = item.SNMPPort
	}
	if target.Community == "" {
		target.Community = item.SNMPCommunity
	}
	if target.Version == "" {
		target.Version = string(item.SNMPVersion)
	}

	if fields := validateSNMPTarget(target); len(fields) > 0 {
		writeError(c, http.StatusUnprocessableEntity, "validation_error", "Data uji koneksi tidak valid.", fields)
		return
	}

	result := s.checker.Test(ctx, target)
	if result.Reachable {
		s.recordHeartbeat(ctx, item.ID)
	}

	s.logger.Info("snmp connectivity test",
		"device_id", item.ID,
		"host", target.Host,
		"port", target.Port,
		"version", target.Version,
		"reachable", result.Reachable,
		"latency_ms", result.LatencyMS,
	)

	c.JSON(http.StatusOK, gin.H{"data": result})
}

func (s *Server) testMikrotikConnection(c *gin.Context, ctx context.Context, item device.Device, input testConnectionInput, connectionType device.ConnectionType) {
	useTLS := item.MikrotikUseTLS
	if input.MikrotikUseTLS != nil {
		useTLS = *input.MikrotikUseTLS
	}

	target := mikrotikcheck.Target{
		Protocol: string(connectionType),
		Host:     strings.TrimSpace(input.IPAddress),
		Port:     input.MikrotikPort,
		Username: strings.TrimSpace(input.MikrotikUsername),
		Password: input.MikrotikPassword,
		UseTLS:   useTLS,
	}
	if target.Host == "" {
		target.Host = item.IPAddress
	}
	if target.Port == 0 {
		target.Port = item.MikrotikPort
	}
	if target.Port == 0 {
		target.Port = device.MikrotikDefaultPort(connectionType, useTLS)
	}
	if target.Username == "" {
		target.Username = item.MikrotikUsername
	}
	if target.Password == "" {
		target.Password = item.MikrotikPassword
	}

	if fields := validateMikrotikTarget(target); len(fields) > 0 {
		writeError(c, http.StatusUnprocessableEntity, "validation_error", "Data uji koneksi tidak valid.", fields)
		return
	}

	result := s.mikrotik.Test(ctx, target)
	if result.Reachable {
		s.recordHeartbeat(ctx, item.ID)
	}

	s.logger.Info("mikrotik connectivity test",
		"device_id", item.ID,
		"connection_type", connectionType,
		"host", target.Host,
		"port", target.Port,
		"tls", target.UseTLS,
		"reachable", result.Reachable,
		"latency_ms", result.LatencyMS,
	)

	c.JSON(http.StatusOK, gin.H{"data": result})
}

func (s *Server) recordHeartbeat(ctx context.Context, id int64) {
	if err := s.devices.MarkSeen(ctx, id, time.Now().UTC()); err != nil {
		// The probe succeeded; a failed heartbeat write must not hide that.
		s.logger.Warn("failed to record device heartbeat", "device_id", id, "error", err)
	}
}

func validateSNMPTarget(target snmpcheck.Target) map[string]string {
	fields := make(map[string]string)

	if net.ParseIP(target.Host) == nil {
		fields["ipAddress"] = "Alamat IP tidak valid."
	}
	if target.Port < 1 || target.Port > 65535 {
		fields["snmpPort"] = "Port SNMP harus antara 1–65535."
	}
	if target.Community == "" || len(target.Community) > 190 {
		fields["snmpCommunity"] = "Community string wajib diisi (maks. 190 karakter)."
	}
	if version := device.Version(target.Version); !version.Valid() {
		fields["snmpVersion"] = "Versi SNMP harus v2c atau v3."
	}

	return fields
}

func validateMikrotikTarget(target mikrotikcheck.Target) map[string]string {
	fields := make(map[string]string)

	if net.ParseIP(target.Host) == nil {
		fields["ipAddress"] = "Alamat IP tidak valid."
	}
	if target.Port < 1 || target.Port > 65535 {
		fields["mikrotikPort"] = "Port koneksi harus antara 1–65535."
	}
	if target.Username == "" || len(target.Username) > 190 {
		fields["mikrotikUsername"] = "Username MikroTik wajib diisi (maks. 190 karakter)."
	}
	if target.Password == "" || len(target.Password) > 255 {
		fields["mikrotikPassword"] = "Password MikroTik wajib diisi (maks. 255 karakter)."
	}

	return fields
}
