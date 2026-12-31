package device

import (
	"fmt"
	"net"
	"strings"
	"time"
)

type Type string

const (
	TypeRouter Type = "router"
	TypeSwitch Type = "switch"
	TypeOLT    Type = "olt"
	TypeONU    Type = "onu"
)

func (t Type) Valid() bool {
	switch t {
	case TypeRouter, TypeSwitch, TypeOLT, TypeONU:
		return true
	default:
		return false
	}
}

type ConnectionType string

const (
	ConnectionSNMP ConnectionType = "snmp"
	ConnectionAPI  ConnectionType = "api"
	ConnectionHTTP ConnectionType = "http"
)

func (c ConnectionType) Valid() bool {
	switch c {
	case ConnectionSNMP, ConnectionAPI, ConnectionHTTP:
		return true
	default:
		return false
	}
}

type Version string

const (
	SNMPv2c Version = "v2c"
	SNMPv3  Version = "v3"
)

func (v Version) Valid() bool {
	return v == SNMPv2c || v == SNMPv3
}

type Status string

const (
	StatusOnline  Status = "online"
	StatusOffline Status = "offline"
	StatusUnknown Status = "unknown"
)

func (s Status) Valid() bool {
	switch s {
	case StatusOnline, StatusOffline, StatusUnknown:
		return true
	default:
		return false
	}
}

// MikrotikDefaultPort returns the conventional RouterOS management port for a
// connection type. Plain API uses 8728 and API-SSL uses 8729; the REST API is
// served by www (80) or www-ssl (443).
func MikrotikDefaultPort(connectionType ConnectionType, useTLS bool) int {
	switch connectionType {
	case ConnectionAPI:
		if useTLS {
			return 8729
		}
		return 8728
	case ConnectionHTTP:
		if useTLS {
			return 443
		}
		return 80
	default:
		return 0
	}
}

type Device struct {
	ID                  int64          `json:"id"`
	Name                string         `json:"name"`
	DeviceType          Type           `json:"deviceType"`
	ConnectionType      ConnectionType `json:"connectionType"`
	IPAddress           string         `json:"ipAddress"`
	SNMPCommunity       string         `json:"snmpCommunity"`
	SNMPVersion         Version        `json:"snmpVersion"`
	SNMPPort            int            `json:"snmpPort"`
	MikrotikUsername    string         `json:"mikrotikUsername"`
	MikrotikPassword    string         `json:"-"`
	MikrotikPort        int            `json:"mikrotikPort"`
	MikrotikUseTLS      bool           `json:"mikrotikUseTls"`
	HasMikrotikPassword bool           `json:"hasMikrotikPassword"`
	UplinkInterface     string         `json:"uplinkInterface"`
	UplinkInterfaces    []string       `json:"uplinkInterfaces"`
	Status              Status         `json:"status"`
	LastSeenAt          *time.Time     `json:"lastSeenAt"`
	UptimeSeconds       *uint64        `json:"uptimeSeconds"`
	DowntimeSeconds     *uint64        `json:"downtimeSeconds"`
	LastDowntimeSeconds *uint64        `json:"lastDowntimeSeconds"`
	StatusChangedAt     *time.Time     `json:"statusChangedAt"`
	LastOfflineAt       *time.Time     `json:"lastOfflineAt"`
	CreatedAt           time.Time      `json:"createdAt"`
	UpdatedAt           time.Time      `json:"updatedAt"`
}

type Input struct {
	Name             string         `json:"name"`
	DeviceType       Type           `json:"deviceType"`
	ConnectionType   ConnectionType `json:"connectionType"`
	IPAddress        string         `json:"ipAddress"`
	SNMPCommunity    string         `json:"snmpCommunity"`
	SNMPVersion      Version        `json:"snmpVersion"`
	SNMPPort         int            `json:"snmpPort"`
	MikrotikUsername string         `json:"mikrotikUsername"`
	MikrotikPassword string         `json:"mikrotikPassword"`
	MikrotikPort     int            `json:"mikrotikPort"`
	MikrotikUseTLS   bool           `json:"mikrotikUseTls"`
	UplinkInterface  string         `json:"uplinkInterface"`
	UplinkInterfaces []string       `json:"uplinkInterfaces"`
}

// ParseUplinkInterfaces splits a comma/semicolon/newline-separated uplink list
// into trimmed, deduplicated interface names while preserving insertion order.
func ParseUplinkInterfaces(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	return NormalizeUplinkSlice(parts)
}

// NormalizeUplinkSlice trims and deduplicates interface names case-insensitively.
func NormalizeUplinkSlice(items []string) []string {
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, raw := range items {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, name)
	}
	return out
}

// JoinUplinkInterfaces canonicalizes a slice of uplink names for DB persistence.
func JoinUplinkInterfaces(items []string) string {
	return strings.Join(NormalizeUplinkSlice(items), ",")
}

// Normalize trims user input and applies defaults for optional fields.
func (in *Input) Normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.IPAddress = strings.TrimSpace(in.IPAddress)
	in.SNMPCommunity = strings.TrimSpace(in.SNMPCommunity)
	in.MikrotikUsername = strings.TrimSpace(in.MikrotikUsername)
	if len(in.UplinkInterfaces) > 0 {
		in.UplinkInterfaces = NormalizeUplinkSlice(in.UplinkInterfaces)
		in.UplinkInterface = strings.Join(in.UplinkInterfaces, ",")
	} else {
		in.UplinkInterfaces = ParseUplinkInterfaces(in.UplinkInterface)
		in.UplinkInterface = strings.Join(in.UplinkInterfaces, ",")
	}

	if in.DeviceType == "" {
		in.DeviceType = TypeRouter
	}
	if in.ConnectionType == "" {
		in.ConnectionType = ConnectionSNMP
	}
	if in.SNMPVersion == "" {
		in.SNMPVersion = SNMPv2c
	}
	if in.SNMPPort == 0 {
		in.SNMPPort = 161
	}

	if in.ConnectionType != ConnectionSNMP {
		// SNMP fields remain usable when the operator switches back, but they
		// must still fit the database constraints.
		if !in.SNMPVersion.Valid() {
			in.SNMPVersion = SNMPv2c
		}
		if in.SNMPPort < 1 || in.SNMPPort > 65535 {
			in.SNMPPort = 161
		}
	}

	if in.MikrotikPort == 0 {
		in.MikrotikPort = MikrotikDefaultPort(in.ConnectionType, in.MikrotikUseTLS)
	}
}

type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("device validation failed on %d field(s)", len(e.Fields))
}

func (in Input) Validate() error {
	fields := make(map[string]string)

	if length := len([]rune(in.Name)); length < 2 || length > 120 {
		fields["name"] = "Nama perangkat harus 2–120 karakter."
	}
	if net.ParseIP(in.IPAddress) == nil {
		fields["ipAddress"] = "Alamat IP tidak valid."
	}
	if !in.DeviceType.Valid() {
		fields["deviceType"] = "Tipe perangkat tidak dikenal."
	}
	if !in.ConnectionType.Valid() {
		fields["connectionType"] = "Tipe koneksi harus snmp, api, atau http."
	}

	switch in.ConnectionType {
	case ConnectionSNMP:
		if !in.SNMPVersion.Valid() {
			fields["snmpVersion"] = "Versi SNMP harus v2c atau v3."
		}
		if in.SNMPPort < 1 || in.SNMPPort > 65535 {
			fields["snmpPort"] = "Port SNMP harus antara 1–65535."
		}
		if in.SNMPCommunity == "" || len(in.SNMPCommunity) > 190 {
			fields["snmpCommunity"] = "Community string wajib diisi (maks. 190 karakter)."
		}
	case ConnectionAPI, ConnectionHTTP:
		if in.MikrotikUsername == "" || len(in.MikrotikUsername) > 190 {
			fields["mikrotikUsername"] = "Username MikroTik wajib diisi (maks. 190 karakter)."
		}
		if in.MikrotikPassword == "" || len(in.MikrotikPassword) > 255 {
			fields["mikrotikPassword"] = "Password MikroTik wajib diisi (maks. 255 karakter)."
		}
		if in.MikrotikPort < 1 || in.MikrotikPort > 65535 {
			fields["mikrotikPort"] = "Port koneksi harus antara 1–65535."
		}
	}

	if len(in.UplinkInterfaces) > 10 {
		fields["uplinkInterface"] = "Maksimal 10 interface uplink per perangkat."
	} else if len(in.UplinkInterface) > 512 {
		fields["uplinkInterface"] = "Total panjang daftar interface uplink maksimal 512 karakter."
	} else {
		for _, iface := range in.UplinkInterfaces {
			if len(iface) > 128 {
				fields["uplinkInterface"] = "Setiap nama interface uplink maksimal 128 karakter."
				break
			}
		}
	}

	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}
