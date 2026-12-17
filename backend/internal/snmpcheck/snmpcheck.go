// Package snmpcheck performs a one-off SNMP GET against a device to verify
// connectivity and credentials before the periodic collector exists.
package snmpcheck

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
)

const (
	oidSysDescr  = "1.3.6.1.2.1.1.1.0"
	oidSysUptime = "1.3.6.1.2.1.1.3.0"
	oidSysName   = "1.3.6.1.2.1.1.5.0"
)

// Target is the connection configuration to probe.
type Target struct {
	Host      string
	Port      int
	Community string
	Version   string
}

// Result is the outcome of a connectivity probe. Reachable is false for
// expected failures such as timeouts or rejected credentials, so the caller
// can always show the message to an operator.
type Result struct {
	Reachable bool   `json:"reachable"`
	LatencyMS int64  `json:"latencyMs"`
	Message   string `json:"message"`
	SysDescr  string `json:"sysDescr,omitempty"`
	SysName   string `json:"sysName,omitempty"`
	SysUptime string `json:"sysUptime,omitempty"`
}

// Checker is the boundary used by HTTP handlers so tests can run without a
// real SNMP agent.
type Checker interface {
	Test(ctx context.Context, target Target) Result
}

type SNMPChecker struct {
	timeout time.Duration
}

func New(timeout time.Duration) *SNMPChecker {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &SNMPChecker{timeout: timeout}
}

func (c *SNMPChecker) Test(ctx context.Context, target Target) Result {
	if target.Version == "v3" {
		return Result{
			Reachable: false,
			Message:   "Uji koneksi SNMP v3 belum didukung karena kredensial v3 belum disimpan. Gunakan SNMP v2c.",
		}
	}
	if net.ParseIP(target.Host) == nil {
		return Result{Reachable: false, Message: "Alamat IP perangkat tidak valid."}
	}
	if target.Port < 1 || target.Port > 65535 {
		return Result{Reachable: false, Message: "Port SNMP harus antara 1–65535."}
	}
	if strings.TrimSpace(target.Community) == "" {
		return Result{Reachable: false, Message: "Community string SNMP belum diisi."}
	}

	timeout := c.timeout
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining > 0 && remaining < timeout {
			timeout = remaining
		}
	}

	params := &gosnmp.GoSNMP{
		Target:    target.Host,
		Port:      uint16(target.Port),
		Community: target.Community,
		Version:   gosnmp.Version2c,
		Timeout:   timeout,
		Retries:   1,
		MaxOids:   10,
		Context:   ctx,
	}

	start := time.Now()
	if err := params.Connect(); err != nil {
		return Result{
			Reachable: false,
			LatencyMS: time.Since(start).Milliseconds(),
			Message:   friendlyError(err),
		}
	}
	defer func() { _ = params.Close() }()

	packet, err := params.Get([]string{oidSysDescr, oidSysUptime, oidSysName})
	latency := time.Since(start).Milliseconds()

	if err != nil {
		return Result{Reachable: false, LatencyMS: latency, Message: friendlyError(err)}
	}
	if packet.Error != gosnmp.NoError {
		return Result{
			Reachable: false,
			LatencyMS: latency,
			Message:   fmt.Sprintf("Perangkat menolak permintaan SNMP: %s.", packet.Error),
		}
	}

	result := Result{
		Reachable: true,
		LatencyMS: latency,
		Message:   "Koneksi SNMP berhasil.",
	}
	for _, variable := range packet.Variables {
		// gosnmp may return OIDs with a leading dot depending on the agent.
		switch strings.TrimPrefix(variable.Name, ".") {
		case oidSysDescr:
			result.SysDescr = valueString(variable)
		case oidSysName:
			result.SysName = valueString(variable)
		case oidSysUptime:
			if ticks, ok := variable.Value.(uint32); ok {
				result.SysUptime = formatUptime(ticks)
			}
		}
	}

	return result
}

func friendlyError(err error) string {
	message := strings.ToLower(err.Error())

	var netErr net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded),
		errors.Is(err, context.Canceled),
		errors.As(err, &netErr) && netErr.Timeout(),
		strings.Contains(message, "timeout"),
		strings.Contains(message, "no response"):
		return "Tidak ada respons SNMP. Periksa IP, port, community string, dan aturan firewall."
	case strings.Contains(message, "authorization"),
		strings.Contains(message, "unknown community"),
		strings.Contains(message, "authentication"):
		return "Perangkat menolak kredensial SNMP. Periksa community string."
	default:
		return "Gagal terhubung via SNMP: " + err.Error()
	}
}

func valueString(variable gosnmp.SnmpPDU) string {
	switch value := variable.Value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(value)
	case []byte:
		return strings.TrimSpace(string(value))
	default:
		return fmt.Sprint(value)
	}
}

func formatUptime(ticks uint32) string {
	total := time.Duration(ticks) * 10 * time.Millisecond
	days := total / (24 * time.Hour)
	total -= days * 24 * time.Hour
	hours := total / time.Hour
	total -= hours * time.Hour
	minutes := total / time.Minute

	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh %dm", days, hours, minutes)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, minutes)
	case minutes > 0:
		return fmt.Sprintf("%dm", minutes)
	default:
		return fmt.Sprintf("%ds", int(total/time.Second))
	}
}
