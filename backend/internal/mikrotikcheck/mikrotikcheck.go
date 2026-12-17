// Package mikrotikcheck probes a MikroTik RouterOS device over the RouterOS API
// or over the RouterOS v7 REST API (HTTP/HTTPS).
package mikrotikcheck

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-routeros/routeros/v3"
)

const (
	ProtocolAPI  = "api"
	ProtocolHTTP = "http"

	maxResponseBytes = 1 << 20
)

var errUnauthorized = errors.New("mikrotik credentials rejected")

// Target is the RouterOS management endpoint to probe.
type Target struct {
	Protocol string
	Host     string
	Port     int
	Username string
	Password string
	UseTLS   bool
}

// Result is the outcome of a connectivity probe. Reachable is false for
// expected failures such as timeouts or rejected credentials, so the caller can
// always show the message to an operator.
type Result struct {
	Protocol  string `json:"protocol"`
	Reachable bool   `json:"reachable"`
	LatencyMS int64  `json:"latencyMs"`
	Message   string `json:"message"`
	Identity  string `json:"identity,omitempty"`
	Version   string `json:"version,omitempty"`
	BoardName string `json:"boardName,omitempty"`
	Uptime    string `json:"uptime,omitempty"`
	CPULoad   int    `json:"cpuLoad,omitempty"`
}

// Checker is the boundary used by HTTP handlers so tests can run without a
// real RouterOS device.
type Checker interface {
	Test(ctx context.Context, target Target) Result
}

type MikrotikChecker struct {
	timeout time.Duration
	client  *http.Client
}

func New(timeout time.Duration) *MikrotikChecker {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &MikrotikChecker{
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

func (c *MikrotikChecker) Test(ctx context.Context, target Target) Result {
	target.Protocol = strings.ToLower(strings.TrimSpace(target.Protocol))
	target.Host = strings.TrimSpace(target.Host)
	target.Username = strings.TrimSpace(target.Username)

	if message := validate(target); message != "" {
		return Result{Protocol: target.Protocol, Message: message}
	}

	if target.Protocol == ProtocolHTTP {
		return c.testHTTP(ctx, target)
	}
	return c.testAPI(ctx, target)
}

func validate(target Target) string {
	if net.ParseIP(target.Host) == nil {
		return "Alamat IP perangkat tidak valid."
	}
	if target.Port < 1 || target.Port > 65535 {
		return "Port koneksi harus antara 1–65535."
	}
	if target.Username == "" {
		return "Username MikroTik wajib diisi."
	}
	if target.Password == "" {
		return "Password MikroTik wajib diisi."
	}

	switch target.Protocol {
	case ProtocolAPI, ProtocolHTTP:
		return ""
	default:
		return "Protokol koneksi MikroTik tidak dikenal."
	}
}

func (c *MikrotikChecker) testAPI(ctx context.Context, target Target) Result {
	start := time.Now()
	client, err := c.dialAPI(ctx, target)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return Result{
			Protocol:  ProtocolAPI,
			LatencyMS: latency,
			Message:   friendlyAPIError(err),
		}
	}
	defer client.Close()

	result := Result{
		Protocol:  ProtocolAPI,
		Reachable: true,
		Message:   successMessage(ProtocolAPI, target.UseTLS),
	}

	resource, err := client.Run("/system/resource/print")
	if err != nil {
		return Result{
			Protocol:  ProtocolAPI,
			LatencyMS: latency,
			Message:   friendlyAPIError(err),
		}
	}
	if values := firstMap(resource); values != nil {
		result.Version = values["version"]
		result.BoardName = values["board-name"]
		result.Uptime = values["uptime"]
		result.CPULoad = parseInt(values["cpu-load"])
	}

	if identity, err := client.Run("/system/identity/print"); err == nil {
		if values := firstMap(identity); values != nil {
			result.Identity = values["name"]
		}
	}

	result.LatencyMS = time.Since(start).Milliseconds()
	return result
}

func (c *MikrotikChecker) dialAPI(ctx context.Context, target Target) (*routeros.Client, error) {
	address := net.JoinHostPort(target.Host, strconv.Itoa(target.Port))

	dialer := net.Dialer{Timeout: c.timeout}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}

	deadline := time.Now().Add(c.timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	if err := conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()
		return nil, err
	}

	var stream io.ReadWriteCloser = conn
	if target.UseTLS {
		tlsConn := tls.Client(conn, &tls.Config{
			ServerName:         target.Host,
			InsecureSkipVerify: true, //nolint:gosec // RouterOS uses a self-signed certificate by default.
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

	if err := client.Login(target.Username, target.Password); err != nil {
		_ = client.Close()
		return nil, err
	}
	return client, nil
}

func (c *MikrotikChecker) testHTTP(ctx context.Context, target Target) Result {
	scheme := "http"
	if target.UseTLS {
		scheme = "https"
	}
	baseURL := scheme + "://" + net.JoinHostPort(target.Host, strconv.Itoa(target.Port))

	start := time.Now()
	resource, err := c.getREST(ctx, baseURL+"/rest/system/resource", target)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return Result{
			Protocol:  ProtocolHTTP,
			LatencyMS: latency,
			Message:   friendlyHTTPError(err),
		}
	}

	result := Result{
		Protocol:  ProtocolHTTP,
		Reachable: true,
		LatencyMS: latency,
		Message:   successMessage(ProtocolHTTP, target.UseTLS),
		Version:   resource["version"],
		BoardName: resource["board-name"],
		Uptime:    resource["uptime"],
		CPULoad:   parseInt(resource["cpu-load"]),
	}

	if identity, err := c.getREST(ctx, baseURL+"/rest/system/identity", target); err == nil {
		result.Identity = identity["name"]
	}

	result.LatencyMS = time.Since(start).Milliseconds()
	return result
}

func (c *MikrotikChecker) getREST(ctx context.Context, url string, target Target) (map[string]string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.SetBasicAuth(target.Username, target.Password)
	request.Header.Set("Accept", "application/json")

	response, err := c.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return nil, errUnauthorized
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("RouterOS membalas HTTP %d", response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return nil, err
	}

	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("respons REST bukan JSON: %w", err)
	}

	values := make(map[string]string, len(payload))
	for key, value := range payload {
		values[key] = fmt.Sprint(value)
	}
	return values, nil
}

func firstMap(reply *routeros.Reply) map[string]string {
	if reply == nil || len(reply.Re) == 0 {
		return nil
	}
	return reply.Re[0].Map
}

func parseInt(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0
	}
	return parsed
}

func successMessage(protocol string, useTLS bool) string {
	switch {
	case protocol == ProtocolAPI && useTLS:
		return "Koneksi MikroTik API-SSL berhasil."
	case protocol == ProtocolAPI:
		return "Koneksi MikroTik API berhasil."
	case useTLS:
		return "Koneksi MikroTik HTTPS berhasil."
	default:
		return "Koneksi MikroTik HTTP berhasil."
	}
}

func friendlyAPIError(err error) string {
	message := strings.ToLower(err.Error())
	var netErr net.Error

	switch {
	case errors.Is(err, context.DeadlineExceeded),
		errors.Is(err, context.Canceled),
		errors.As(err, &netErr) && netErr.Timeout(),
		strings.Contains(message, "timeout"),
		strings.Contains(message, "i/o timeout"):
		return "Tidak ada respons RouterOS API. Periksa IP, port, dan aturan firewall."
	case strings.Contains(message, "invalid user name or password"),
		strings.Contains(message, "invalid password"):
		return "Perangkat menolak kredensial MikroTik. Periksa username dan password."
	case strings.Contains(message, "not permitted"),
		strings.Contains(message, "not enough permissions"):
		return "User MikroTik tidak memiliki izin membaca resource perangkat."
	case strings.Contains(message, "connection refused"):
		return "Koneksi API ditolak. Pastikan service api atau api-ssl aktif di RouterOS."
	case strings.Contains(message, "certificate"),
		strings.Contains(message, "tls"),
		strings.Contains(message, "handshake"):
		return "TLS gagal. Pastikan service api-ssl aktif dan gunakan opsi API-SSL."
	default:
		return "Gagal terhubung via RouterOS API: " + err.Error()
	}
}

func friendlyHTTPError(err error) string {
	message := strings.ToLower(err.Error())
	var netErr net.Error

	switch {
	case errors.Is(err, errUnauthorized):
		return "Perangkat menolak kredensial MikroTik. Periksa username dan password."
	case errors.Is(err, context.DeadlineExceeded),
		errors.Is(err, context.Canceled),
		errors.As(err, &netErr) && netErr.Timeout(),
		strings.Contains(message, "timeout"):
		return "Tidak ada respons HTTP. Periksa IP, port, dan aturan firewall."
	case strings.Contains(message, "connection refused"):
		return "Koneksi HTTP ditolak. Pastikan service www atau www-ssl aktif di RouterOS."
	case strings.Contains(message, "certificate"),
		strings.Contains(message, "tls"),
		strings.Contains(message, "handshake"):
		return "TLS gagal. Pastikan service www-ssl aktif dan gunakan opsi HTTPS."
	default:
		return "Gagal terhubung via HTTP: " + err.Error()
	}
}
