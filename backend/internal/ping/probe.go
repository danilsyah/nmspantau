package ping

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-routeros/routeros/v3"

	"nmsjaringanku/backend/internal/device"
)

const maxResponseBytes = 1 << 20

// Prober runs one RouterOS ping command. It is an interface so the worker can
// be tested without a real router.
type Prober interface {
	Probe(ctx context.Context, dev device.Device, target Target, count int) ProbeResult
}

type RouterOSProber struct {
	timeout time.Duration
	client  *http.Client
}

func NewProber(timeout time.Duration) *RouterOSProber {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &RouterOSProber{
		timeout: timeout,
		client: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				// RouterOS ships with a self-signed certificate by default.
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
			},
		},
	}
}

func (p *RouterOSProber) Probe(ctx context.Context, dev device.Device, target Target, count int) ProbeResult {
	if count < 1 {
		count = DefaultCount
	}
	if net.ParseIP(dev.IPAddress) == nil || dev.MikrotikPort < 1 || dev.MikrotikPort > 65535 ||
		strings.TrimSpace(dev.MikrotikUsername) == "" || dev.MikrotikPassword == "" {
		return failedProbe(count, "Konfigurasi MikroTik tidak valid.")
	}
	switch dev.ConnectionType {
	case device.ConnectionHTTP:
		return p.probeHTTP(ctx, dev, target, count)
	case device.ConnectionAPI:
		return p.probeAPI(ctx, dev, target, count)
	default:
		return failedProbe(count, "Pengukuran ping hanya tersedia untuk perangkat MikroTik API/HTTP.")
	}
}

func (p *RouterOSProber) probeAPI(ctx context.Context, dev device.Device, target Target, count int) ProbeResult {
	client, err := p.dialAPI(ctx, dev)
	if err != nil {
		return failedProbe(count, err.Error())
	}
	defer func() { _ = client.Close() }()

	// RouterOS names the /ping target "address" (not "host").
	reply, err := client.Run("/ping", "=address="+target.Host, "=count="+strconv.Itoa(count))
	if err != nil {
		return failedProbe(count, err.Error())
	}

	rows := make([]map[string]string, 0, len(reply.Re))
	for _, sentence := range reply.Re {
		rows = append(rows, sentence.Map)
	}
	return parsePingRows(rows, count)
}

func (p *RouterOSProber) dialAPI(ctx context.Context, dev device.Device) (*routeros.Client, error) {
	address := net.JoinHostPort(dev.IPAddress, strconv.Itoa(dev.MikrotikPort))
	dialer := net.Dialer{Timeout: p.timeout}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}

	deadline := time.Now().Add(p.timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	if err := conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()
		return nil, err
	}

	var stream io.ReadWriteCloser = conn
	if dev.MikrotikUseTLS {
		tlsConn := tls.Client(conn, &tls.Config{
			ServerName:         dev.IPAddress,
			InsecureSkipVerify: true, //nolint:gosec
		})
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return nil, err
		}
		stream = tlsConn
	}

	client, err := routeros.NewClient(stream)
	if err != nil {
		_ = stream.Close()
		return nil, err
	}
	client.SetLogHandler(slog.New(slog.NewTextHandler(io.Discard, nil)).Handler())

	if err := client.Login(dev.MikrotikUsername, dev.MikrotikPassword); err != nil {
		_ = client.Close()
		return nil, err
	}
	return client, nil
}

func (p *RouterOSProber) probeHTTP(ctx context.Context, dev device.Device, target Target, count int) ProbeResult {
	scheme := "http"
	if dev.MikrotikUseTLS {
		scheme = "https"
	}
	url := scheme + "://" + net.JoinHostPort(dev.IPAddress, strconv.Itoa(dev.MikrotikPort)) + "/rest/ping"

	payload, err := json.Marshal(map[string]any{"address": target.Host, "count": count})
	if err != nil {
		return failedProbe(count, err.Error())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return failedProbe(count, err.Error())
	}
	req.SetBasicAuth(dev.MikrotikUsername, dev.MikrotikPassword)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return failedProbe(count, err.Error())
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return failedProbe(count, err.Error())
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := "RouterOS membalas HTTP " + strconv.Itoa(resp.StatusCode) + " untuk perintah ping."
		var detail struct {
			Detail string `json:"detail"`
			Error  string `json:"message"`
		}
		if err := json.Unmarshal(body, &detail); err == nil {
			if reason := firstNonEmpty(detail.Detail, detail.Error); reason != "" {
				message += " " + reason
			}
		}
		return failedProbe(count, message)
	}

	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		return failedProbe(count, "Respons ping bukan JSON valid.")
	}

	switch value := decoded.(type) {
	case []any:
		rows := make([]map[string]string, 0, len(value))
		for _, item := range value {
			if row, ok := item.(map[string]any); ok {
				rows = append(rows, stringifyMap(row))
			}
		}
		return parsePingRows(rows, count)
	case map[string]any:
		message := firstString(stringifyMap(value), "message", "detail", "error")
		if message == "" {
			message = "RouterOS tidak mengembalikan hasil ping."
		}
		return failedProbe(count, message)
	default:
		return failedProbe(count, "Format respons ping tidak dikenal.")
	}
}

func failedProbe(count int, message string) ProbeResult {
	return ProbeResult{Sent: count, Message: message}
}

// parsePingRows turns RouterOS ping rows into a probe result. An answered
// probe carries a time (or avg-rtt) value; a timeout only carries a status
// and received=0. RouterOS REST reports received as a cumulative counter,
// while the API reports true/false, so a numeric zero is also treated as a
// timeout.
func parsePingRows(rows []map[string]string, count int) ProbeResult {
	result := ProbeResult{Sent: count}
	times := make([]float64, 0, count)

	for _, row := range rows {
		if raw, ok := row["received"]; ok {
			received := strings.ToLower(strings.TrimSpace(raw))
			if received == "false" || received == "no" || received == "0" {
				continue
			}
		}
		latency := parseTimeMS(row["time"])
		if latency == nil {
			latency = parseTimeMS(row["avg-rtt"])
		}
		if latency == nil {
			continue
		}
		result.Received++
		times = append(times, *latency)
	}

	if len(times) > 0 {
		sum := float64(0)
		max := times[0]
		for _, value := range times {
			sum += value
			if value > max {
				max = value
			}
		}
		avg := math.Round(sum/float64(len(times))*100) / 100
		maxRounded := math.Round(max*100) / 100
		result.AvgLatencyMS = &avg
		result.MaxLatencyMS = &maxRounded
	}
	if result.Received == 0 {
		result.Message = "Tidak ada balasan ping dari target."
	}
	return result
}

var durationPart = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(ns|us|µs|ms|s|m|h)?`)

// parseTimeMS understands RouterOS duration strings, including compound
// values such as "6ms912us" and "1s500ms". A bare number is milliseconds.
func parseTimeMS(raw string) *float64 {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" || strings.HasPrefix(raw, "-") {
		return nil
	}

	parts := durationPart.FindAllStringSubmatch(raw, -1)
	if len(parts) == 0 {
		return nil
	}

	var total float64
	matched := false
	for _, part := range parts {
		value, err := strconv.ParseFloat(part[1], 64)
		if err != nil {
			continue
		}
		switch part[2] {
		case "ns":
			value /= 1_000_000
		case "us", "µs":
			value /= 1000
		case "s":
			value *= 1000
		case "m":
			value *= 60_000
		case "h":
			value *= 3_600_000
		}
		total += value
		matched = true
	}
	if !matched || math.IsNaN(total) || math.IsInf(total, 0) || total < 0 {
		return nil
	}
	return &total
}

func stringifyMap(raw map[string]any) map[string]string {
	out := make(map[string]string, len(raw))
	for key, value := range raw {
		switch typed := value.(type) {
		case string:
			out[key] = typed
		case float64:
			out[key] = strconv.FormatFloat(typed, 'f', -1, 64)
		case bool:
			out[key] = strconv.FormatBool(typed)
		default:
			out[key] = ""
		}
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func firstString(values map[string]string, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(values[key]); value != "" {
			return value
		}
	}
	return ""
}
