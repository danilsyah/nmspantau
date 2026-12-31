package collector

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-routeros/routeros/v3"

	"nmsjaringanku/backend/internal/device"
	"nmsjaringanku/backend/internal/subscribers"
)

const maxMikrotikResponseBytes = 2 << 20

type MikrotikPoller struct {
	timeout time.Duration
	client  *http.Client
}

func NewMikrotikPoller(timeout time.Duration) *MikrotikPoller {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &MikrotikPoller{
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

func (p *MikrotikPoller) Poll(ctx context.Context, dev device.Device) Sample {
	now := time.Now().UTC()
	if net.ParseIP(dev.IPAddress) == nil || dev.MikrotikPort < 1 || dev.MikrotikPort > 65535 ||
		strings.TrimSpace(dev.MikrotikUsername) == "" || dev.MikrotikPassword == "" {
		return Sample{
			RecordedAt: now,
			Reachable:  false,
			PacketLoss: floatPtr(100),
			Message:    "invalid MikroTik target configuration",
		}
	}

	if dev.ConnectionType == device.ConnectionHTTP {
		return p.pollHTTP(ctx, dev, now)
	}
	return p.pollAPI(ctx, dev, now)
}

func (p *MikrotikPoller) pollAPI(ctx context.Context, dev device.Device, now time.Time) Sample {
	start := time.Now()
	client, err := p.dialAPI(ctx, dev)
	if err != nil {
		return Sample{
			RecordedAt: now,
			Reachable:  false,
			PacketLoss: floatPtr(100),
			Message:    err.Error(),
		}
	}
	defer client.Close()

	resource, err := client.Run("/system/resource/print")
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return Sample{
			RecordedAt: now,
			Reachable:  false,
			PacketLoss: floatPtr(100),
			Message:    err.Error(),
		}
	}

	sample := Sample{
		RecordedAt: now,
		Reachable:  true,
		LatencyMS:  int64Ptr(latency),
		PacketLoss: floatPtr(0),
	}

	if len(resource.Re) > 0 {
		sample.CPUUsage, sample.MemUsage = parseMikrotikResource(resource.Re[0].Map)
		if rawUp := strings.TrimSpace(resource.Re[0].Map["uptime"]); rawUp != "" {
			if secs := subscribers.ParseRouterOSUptime(rawUp); secs > 0 {
				sample.UptimeSeconds = uint64Ptr(secs)
			}
		}
	}

	var activePPPRows []map[string]string
	pppPolled := false
	if dev.DeviceType == device.TypeRouter {
		if active, err := client.Run("/ppp/active/print", "=.proplist=.id,name,address,caller-id,uptime,service"); err == nil {
			pppPolled = true
			activePPPRows = make([]map[string]string, 0, len(active.Re))
			for _, re := range active.Re {
				activePPPRows = append(activePPPRows, re.Map)
			}
		}

		var hotspotRows []map[string]string
		hotspotPolled := false
		if hs, err := client.Run("/ip/hotspot/active/print", "=.proplist=.id,user,address,mac-address,uptime,bytes-in,bytes-out"); err == nil {
			hotspotPolled = true
			hotspotRows = make([]map[string]string, 0, len(hs.Re))
			for _, re := range hs.Re {
				hotspotRows = append(hotspotRows, re.Map)
			}
		}

		if pppPolled || hotspotPolled {
			sample.SubscribersPolled = true
			sample.Subscribers = append(
				parseMikrotikPPPActive(activePPPRows),
				parseMikrotikHotspotActive(hotspotRows)...,
			)
		}
	}

	if ifaces, err := client.Run("/interface/print"); err == nil {
		rows := make([]map[string]string, 0, len(ifaces.Re))
		for _, re := range ifaces.Re {
			rows = append(rows, re.Map)
		}
		sample.Interfaces = collectMikrotikInterfaces(rows)
		if hasPPPoEInterfaces(sample.Interfaces) {
			activeRows := activePPPRows
			if !pppPolled {
				if active, err := client.Run("/ppp/active/print", "=.proplist=name,caller-id"); err == nil {
					activeRows = make([]map[string]string, 0, len(active.Re))
					for _, re := range active.Re {
						activeRows = append(activeRows, re.Map)
					}
				}
			}
			var secretRows []map[string]string
			if secrets, err := client.Run("/ppp/secret/print", "=.proplist=name,caller-id,last-caller-id"); err == nil {
				secretRows = make([]map[string]string, 0, len(secrets.Re))
				for _, re := range secrets.Re {
					secretRows = append(secretRows, re.Map)
				}
			}
			applyMikrotikPPPCallerIDs(sample.Interfaces, activeRows, secretRows)
		}
		sample.IfInOctets, sample.IfOutOctets = sumInterfaceSamples(sample.Interfaces)
	}

	return sample
}

func (p *MikrotikPoller) dialAPI(ctx context.Context, dev device.Device) (*routeros.Client, error) {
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

func (p *MikrotikPoller) pollHTTP(ctx context.Context, dev device.Device, now time.Time) Sample {
	scheme := "http"
	if dev.MikrotikUseTLS {
		scheme = "https"
	}
	baseURL := scheme + "://" + net.JoinHostPort(dev.IPAddress, strconv.Itoa(dev.MikrotikPort))

	start := time.Now()
	var resource map[string]any
	if err := p.getREST(ctx, baseURL+"/rest/system/resource", dev, &resource); err != nil {
		return Sample{
			RecordedAt: now,
			Reachable:  false,
			PacketLoss: floatPtr(100),
			Message:    err.Error(),
		}
	}
	latency := time.Since(start).Milliseconds()

	sample := Sample{
		RecordedAt: now,
		Reachable:  true,
		LatencyMS:  int64Ptr(latency),
		PacketLoss: floatPtr(0),
	}
	resMap := stringifyMap(resource)
	sample.CPUUsage, sample.MemUsage = parseMikrotikResource(resMap)
	if rawUp := strings.TrimSpace(resMap["uptime"]); rawUp != "" {
		if secs := subscribers.ParseRouterOSUptime(rawUp); secs > 0 {
			sample.UptimeSeconds = uint64Ptr(secs)
		}
	}

	var activePPPRows []map[string]string
	pppPolled := false
	if dev.DeviceType == device.TypeRouter {
		var activeRaw []map[string]any
		if err := p.getREST(ctx, baseURL+"/rest/ppp/active", dev, &activeRaw); err == nil {
			pppPolled = true
			activePPPRows = make([]map[string]string, 0, len(activeRaw))
			for _, item := range activeRaw {
				activePPPRows = append(activePPPRows, stringifyMap(item))
			}
		}

		var hotspotRaw []map[string]any
		var hotspotRows []map[string]string
		hotspotPolled := false
		if err := p.getREST(ctx, baseURL+"/rest/ip/hotspot/active", dev, &hotspotRaw); err == nil {
			hotspotPolled = true
			hotspotRows = make([]map[string]string, 0, len(hotspotRaw))
			for _, item := range hotspotRaw {
				hotspotRows = append(hotspotRows, stringifyMap(item))
			}
		}

		if pppPolled || hotspotPolled {
			sample.SubscribersPolled = true
			sample.Subscribers = append(
				parseMikrotikPPPActive(activePPPRows),
				parseMikrotikHotspotActive(hotspotRows)...,
			)
		}
	}

	var ifaces []map[string]any
	if err := p.getREST(ctx, baseURL+"/rest/interface", dev, &ifaces); err == nil {
		rows := make([]map[string]string, 0, len(ifaces))
		for _, item := range ifaces {
			rows = append(rows, stringifyMap(item))
		}
		sample.Interfaces = collectMikrotikInterfaces(rows)
		if hasPPPoEInterfaces(sample.Interfaces) {
			activeRows := activePPPRows
			if !pppPolled {
				var activeRaw []map[string]any
				if err := p.getREST(ctx, baseURL+"/rest/ppp/active", dev, &activeRaw); err == nil {
					activeRows = make([]map[string]string, 0, len(activeRaw))
					for _, item := range activeRaw {
						activeRows = append(activeRows, stringifyMap(item))
					}
				}
			}
			var secretRaw []map[string]any
			var secretRows []map[string]string
			if err := p.getREST(ctx, baseURL+"/rest/ppp/secret", dev, &secretRaw); err == nil {
				secretRows = make([]map[string]string, 0, len(secretRaw))
				for _, item := range secretRaw {
					secretRows = append(secretRows, stringifyMap(item))
				}
			}
			applyMikrotikPPPCallerIDs(sample.Interfaces, activeRows, secretRows)
		}
		sample.IfInOctets, sample.IfOutOctets = sumInterfaceSamples(sample.Interfaces)
	}

	return sample
}

func (p *MikrotikPoller) getREST(ctx context.Context, url string, dev device.Device, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(dev.MikrotikUsername, dev.MikrotikPassword)
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &httpStatusError{code: resp.StatusCode}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxMikrotikResponseBytes))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, dest)
}

type httpStatusError struct {
	code int
}

func (e *httpStatusError) Error() string {
	return "mikrotik HTTP status " + strconv.Itoa(e.code)
}

func parseMikrotikResource(values map[string]string) (*float64, *float64) {
	var cpuPtr, memPtr *float64

	if rawCPU := strings.TrimSpace(values["cpu-load"]); rawCPU != "" {
		if cpu, err := strconv.ParseFloat(rawCPU, 64); err == nil && cpu >= 0 && cpu <= 100 {
			cpuPtr = floatPtr(roundTwoDecimals(cpu))
		}
	}

	totalMem, errTotal := strconv.ParseFloat(strings.TrimSpace(values["total-memory"]), 64)
	freeMem, errFree := strconv.ParseFloat(strings.TrimSpace(values["free-memory"]), 64)
	if errTotal == nil && errFree == nil && totalMem > 0 && freeMem >= 0 && freeMem <= totalMem {
		usedPct := math.Min(100, math.Max(0, ((totalMem-freeMem)/totalMem)*100))
		memPtr = floatPtr(roundTwoDecimals(usedPct))
	}

	return cpuPtr, memPtr
}

// collectMikrotikInterfaces returns every interface with counters, including
// virtual ones such as bridge, vlan, bond, and tunnel. Loopback (which has no
// meaningful traffic) is the only type skipped.
func collectMikrotikInterfaces(rows []map[string]string) []InterfaceSample {
	samples := make([]InterfaceSample, 0, len(rows))

	for index, row := range rows {
		ifType := strings.ToLower(strings.TrimSpace(row["type"]))
		if ifType == "loopback" {
			continue
		}

		rx, errRx := strconv.ParseUint(strings.TrimSpace(row["rx-byte"]), 10, 64)
		tx, errTx := strconv.ParseUint(strings.TrimSpace(row["tx-byte"]), 10, 64)
		if errRx != nil || errTx != nil {
			continue
		}

		name := strings.TrimSpace(row["name"])
		if name == "" {
			name = "if" + strconv.Itoa(index)
		}
		status := InterfaceUnknown
		running := strings.ToLower(strings.TrimSpace(row["running"]))
		disabled := strings.ToLower(strings.TrimSpace(row["disabled"]))
		switch {
		case disabled == "true" || disabled == "yes":
			status = InterfaceDown
		case running == "true" || running == "yes":
			status = InterfaceUp
		case running == "false" || running == "no":
			status = InterfaceDown
		}

		samples = append(samples, InterfaceSample{
			Name:      name,
			InOctets:  uint64Ptr(rx),
			OutOctets: uint64Ptr(tx),
			Status:    status,
		})
	}

	return samples
}

func hasPPPoEInterfaces(samples []InterfaceSample) bool {
	for _, sample := range samples {
		if pppoeUsernameFromInterface(sample.Name) != "" {
			return true
		}
	}
	return false
}

// applyMikrotikPPPCallerIDs attaches PPPoE Caller IDs to matching PPPoE
// interfaces using active sessions first and secret last-caller-id as fallback.
func applyMikrotikPPPCallerIDs(samples []InterfaceSample, activeRows, secretRows []map[string]string) {
	if len(samples) == 0 || (len(activeRows) == 0 && len(secretRows) == 0) {
		return
	}

	callerByUser := make(map[string]string, len(activeRows)+len(secretRows))
	for _, row := range secretRows {
		user := strings.ToLower(strings.TrimSpace(row["name"]))
		if user == "" {
			continue
		}
		callerID := strings.TrimSpace(row["last-caller-id"])
		if callerID == "" {
			callerID = strings.TrimSpace(row["caller-id"])
		}
		if callerID != "" {
			callerByUser[user] = callerID
		}
	}
	for _, row := range activeRows {
		user := strings.ToLower(strings.TrimSpace(row["name"]))
		callerID := strings.TrimSpace(row["caller-id"])
		if user != "" && callerID != "" {
			callerByUser[user] = callerID
		}
	}

	for i := range samples {
		user := pppoeUsernameFromInterface(samples[i].Name)
		if user == "" {
			continue
		}
		if callerID, ok := callerByUser[strings.ToLower(user)]; ok {
			samples[i].CallerID = callerID
		}
	}
}

func pppoeUsernameFromInterface(name string) string {
	trimmed := strings.TrimSpace(name)
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "<pppoe-") && strings.HasSuffix(trimmed, ">") && len(trimmed) > len("<pppoe->") {
		return strings.TrimSpace(trimmed[len("<pppoe-") : len(trimmed)-1])
	}
	if strings.HasPrefix(lower, "pppoe-") && len(trimmed) > len("pppoe-") {
		return strings.TrimSpace(trimmed[len("pppoe-"):])
	}
	return ""
}

// sumMikrotikInterfaceBytes keeps the historical device-wide aggregate:
// physical ports when present, otherwise non-bridge/non-vlan ports. Virtual
// interfaces overlap their member ports, so including them here would double
// count traffic in network_metrics.
func sumMikrotikInterfaceBytes(rows []map[string]string) (*uint64, *uint64) {
	var (
		physicalIn  uint64
		physicalOut uint64
		hasPhysical bool

		fallbackIn  uint64
		fallbackOut uint64
		hasFallback bool
	)

	for _, row := range rows {
		ifType := strings.ToLower(strings.TrimSpace(row["type"]))
		if ifType == "loopback" {
			continue
		}

		rx, errRx := strconv.ParseUint(strings.TrimSpace(row["rx-byte"]), 10, 64)
		tx, errTx := strconv.ParseUint(strings.TrimSpace(row["tx-byte"]), 10, 64)
		if errRx != nil || errTx != nil {
			continue
		}

		if isPhysicalMikrotikInterface(ifType) {
			physicalIn += rx
			physicalOut += tx
			hasPhysical = true
			continue
		}
		if ifType != "bridge" && ifType != "vlan" {
			fallbackIn += rx
			fallbackOut += tx
			hasFallback = true
		}
	}

	if hasPhysical {
		return uint64Ptr(physicalIn), uint64Ptr(physicalOut)
	}
	if hasFallback {
		return uint64Ptr(fallbackIn), uint64Ptr(fallbackOut)
	}
	return nil, nil
}

func isPhysicalMikrotikInterface(ifType string) bool {
	switch ifType {
	case "ether", "sfp", "sfp-sfpplus", "qsfpplus", "wlan", "wifi", "lte":
		return true
	default:
		return false
	}
}

func stringifyMap(raw map[string]any) map[string]string {
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		switch typed := v.(type) {
		case string:
			out[k] = typed
		case float64:
			out[k] = strconv.FormatFloat(typed, 'f', -1, 64)
		case bool:
			out[k] = strconv.FormatBool(typed)
		}
	}
	return out
}

func parseMikrotikPPPActive(rows []map[string]string) []SubscriberSample {
	samples := make([]SubscriberSample, 0, len(rows))
	for _, row := range rows {
		service := strings.ToLower(strings.TrimSpace(row["service"]))
		if service != "" && service != "pppoe" && service != "any" {
			continue
		}
		user := strings.TrimSpace(row["name"])
		if user == "" {
			continue
		}
		ip := strings.TrimSpace(row["address"])
		callerID := strings.TrimSpace(row["caller-id"])
		key := user
		if ip != "" {
			key = user + "@" + ip
		}
		samples = append(samples, SubscriberSample{
			ServiceType:   subscribers.ServicePPPoE,
			SessionKey:    key,
			Username:      user,
			IPAddress:     ip,
			CallerID:      callerID,
			UptimeSeconds: subscribers.ParseRouterOSUptime(row["uptime"]),
		})
	}
	return samples
}

func parseMikrotikHotspotActive(rows []map[string]string) []SubscriberSample {
	samples := make([]SubscriberSample, 0, len(rows))
	for _, row := range rows {
		user := strings.TrimSpace(row["user"])
		if user == "" {
			continue
		}
		ip := strings.TrimSpace(row["address"])
		mac := strings.TrimSpace(row["mac-address"])
		key := user
		switch {
		case mac != "":
			key = user + "@" + mac
		case ip != "":
			key = user + "@" + ip
		}
		var inPtr, outPtr *uint64
		if rawIn := strings.TrimSpace(row["bytes-in"]); rawIn != "" {
			if v, err := strconv.ParseUint(rawIn, 10, 64); err == nil {
				inPtr = uint64Ptr(v)
			}
		}
		if rawOut := strings.TrimSpace(row["bytes-out"]); rawOut != "" {
			if v, err := strconv.ParseUint(rawOut, 10, 64); err == nil {
				outPtr = uint64Ptr(v)
			}
		}
		samples = append(samples, SubscriberSample{
			ServiceType:   subscribers.ServiceHotspot,
			SessionKey:    key,
			Username:      user,
			IPAddress:     ip,
			CallerID:      mac,
			UptimeSeconds: subscribers.ParseRouterOSUptime(row["uptime"]),
			InOctets:      inPtr,
			OutOctets:     outPtr,
		})
	}
	return samples
}
