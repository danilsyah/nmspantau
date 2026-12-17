package oltonu

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"

	"nmsjaringanku/backend/internal/device"
)

const oidSysObjectID = "1.3.6.1.2.1.1.2.0"

// C-Data / NSCRTV EPON Enterprise MIB (1.3.6.1.4.1.17409)
const (
	oidCDataPrefix         = "1.3.6.1.4.1.17409"
	oidCDataONUName        = "1.3.6.1.4.1.17409.2.3.4.1.1.2"
	oidCDataONUMAC         = "1.3.6.1.4.1.17409.2.3.4.1.1.7"
	oidCDataONUStatus      = "1.3.6.1.4.1.17409.2.3.4.1.1.8"
	oidCDataONUDistance    = "1.3.6.1.4.1.17409.2.3.4.1.1.15"
	oidCDataONURegisterSec = "1.3.6.1.4.1.17409.2.3.4.1.1.18"
	oidCDataONURxPower     = "1.3.6.1.4.1.17409.2.3.4.2.1.4"
	oidCDataONUTxPower     = "1.3.6.1.4.1.17409.2.3.4.2.1.5"
	oidCDataONUTemp        = "1.3.6.1.4.1.17409.2.3.4.2.1.8"
)

// HIOSO EPON Enterprise MIB (1.3.6.1.4.1.25355)
const (
	oidHiosoPrefix      = "1.3.6.1.4.1.25355"
	oidHiosoONUMAC      = "1.3.6.1.4.1.25355.3.2.6.3.2.1.11"
	oidHiosoONUDistance = "1.3.6.1.4.1.25355.3.2.6.3.2.1.25"
	oidHiosoONUName     = "1.3.6.1.4.1.25355.3.2.6.3.2.1.37"
	oidHiosoONUStatus   = "1.3.6.1.4.1.25355.3.2.6.3.2.1.39"
	oidHiosoONUTxPower  = "1.3.6.1.4.1.25355.3.2.6.14.2.1.4"
	oidHiosoONUTemp     = "1.3.6.1.4.1.25355.3.2.6.14.2.1.7"
	oidHiosoONURxPower  = "1.3.6.1.4.1.25355.3.2.6.14.2.1.8"
)

var cdataLabelPattern = regexp.MustCompile(`(?i)(\d+/\d+/\d+)\s+onu\s+(\d+)`)

// Poller discovers and collects ONU status and optical diagnostics from an OLT.
type Poller interface {
	PollONUs(ctx context.Context, dev device.Device) ([]PolledONU, error)
}

type SNMPPoller struct {
	timeout time.Duration
}

func NewSNMPPoller(timeout time.Duration) *SNMPPoller {
	if timeout <= 0 {
		timeout = 35 * time.Second
	}
	return &SNMPPoller{timeout: timeout}
}

func (p *SNMPPoller) PollONUs(ctx context.Context, dev device.Device) ([]PolledONU, error) {
	if dev.ConnectionType != device.ConnectionSNMP {
		return nil, errors.New("monitoring ONU OLT hanya mendukung koneksi SNMP")
	}
	if dev.SNMPVersion == device.SNMPv3 {
		return nil, errors.New("polling ONU SNMP v3 belum didukung; gunakan SNMP v2c")
	}
	if net.ParseIP(dev.IPAddress) == nil || dev.SNMPPort < 1 || dev.SNMPPort > 65535 || strings.TrimSpace(dev.SNMPCommunity) == "" {
		return nil, errors.New("konfigurasi target SNMP OLT tidak valid")
	}

	perPacketTimeout := 8 * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil, context.DeadlineExceeded
		}
		if remaining < perPacketTimeout {
			perPacketTimeout = remaining
		}
	}

	client := &gosnmp.GoSNMP{
		Target:         dev.IPAddress,
		Port:           uint16(dev.SNMPPort),
		Community:      dev.SNMPCommunity,
		Version:        gosnmp.Version2c,
		Timeout:        perPacketTimeout,
		Retries:        1,
		MaxOids:        10,
		MaxRepetitions: 20,
		Context:        ctx,
	}

	if err := client.Connect(); err != nil {
		return nil, fmt.Errorf("connect OLT SNMP: %w", err)
	}
	defer func() { _ = client.Close() }()

	sysObjID := ""
	if pkt, err := client.Get([]string{oidSysObjectID}); err == nil && pkt.Error == gosnmp.NoError && len(pkt.Variables) > 0 {
		sysObjID = strings.TrimPrefix(pduStringValue(pkt.Variables[0]), ".")
	}

	switch {
	case strings.HasPrefix(sysObjID, oidHiosoPrefix):
		return p.pollHioso(client)
	case strings.HasPrefix(sysObjID, oidCDataPrefix):
		return p.pollCData(client)
	default:
		if items, err := p.pollCData(client); err == nil && len(items) > 0 {
			return items, nil
		}
		if items, err := p.pollHioso(client); err == nil && len(items) > 0 {
			return items, nil
		}
		return nil, fmt.Errorf("MIB OLT tidak dikenali (sysObjectID=%q)", sysObjID)
	}
}

func (p *SNMPPoller) pollCData(client *gosnmp.GoSNMP) ([]PolledONU, error) {
	names, err := client.BulkWalkAll(oidCDataONUName)
	if err != nil {
		return nil, fmt.Errorf("walk C-Data ONU table: %w", err)
	}
	macs, err := client.BulkWalkAll(oidCDataONUMAC)
	if err != nil {
		return nil, fmt.Errorf("walk C-Data ONU MAC: %w", err)
	}
	statuses, err := client.BulkWalkAll(oidCDataONUStatus)
	if err != nil {
		return nil, fmt.Errorf("walk C-Data ONU status: %w", err)
	}
	distances, _ := client.BulkWalkAll(oidCDataONUDistance)
	regSecs, _ := client.BulkWalkAll(oidCDataONURegisterSec)
	rxPowers, _ := client.BulkWalkAll(oidCDataONURxPower)
	txPowers, _ := client.BulkWalkAll(oidCDataONUTxPower)
	temps, _ := client.BulkWalkAll(oidCDataONUTemp)

	return parseCDataONUs(names, macs, statuses, distances, regSecs, rxPowers, txPowers, temps), nil
}

func (p *SNMPPoller) pollHioso(client *gosnmp.GoSNMP) ([]PolledONU, error) {
	macs, err := client.BulkWalkAll(oidHiosoONUMAC)
	if err != nil {
		return nil, fmt.Errorf("walk HIOSO ONU MAC: %w", err)
	}
	statuses, err := client.BulkWalkAll(oidHiosoONUStatus)
	if err != nil {
		return nil, fmt.Errorf("walk HIOSO ONU status: %w", err)
	}
	names, _ := client.BulkWalkAll(oidHiosoONUName)
	distances, _ := client.BulkWalkAll(oidHiosoONUDistance)

	// HIOSO queries DDM per ONU on optical walks, so smaller MaxRepetitions
	// prevents a single GetBulk response from timing out.
	client.MaxRepetitions = 5
	txPowers, _ := client.BulkWalkAll(oidHiosoONUTxPower)
	rxPowers, _ := client.BulkWalkAll(oidHiosoONURxPower)
	temps, _ := client.BulkWalkAll(oidHiosoONUTemp)

	return parseHiosoONUs(macs, statuses, names, distances, txPowers, rxPowers, temps), nil
}

func parseCDataONUs(names, macs, statuses, distances, regSecs, rxPowers, txPowers, temps []gosnmp.SnmpPDU) []PolledONU {
	byKey := make(map[string]*PolledONU)
	ensure := func(key string) *PolledONU {
		item, ok := byKey[key]
		if !ok {
			item = &PolledONU{ONUKey: key, Status: StatusUnknown}
			byKey[key] = item
		}
		return item
	}

	for _, pdu := range names {
		key := suffixAfterPrefix(pdu.Name, oidCDataONUName)
		if key == "" {
			continue
		}
		item := ensure(key)
		label := pduStringValue(pdu)
		item.OLTName = label
		if pon, num, ok := parseCDataLabel(label); ok {
			item.PONPort = pon
			item.ONUNumber = num
		} else if pon, num, ok := decodeCDataIndex(key); ok {
			item.PONPort = pon
			item.ONUNumber = num
		}
	}

	for _, pdu := range macs {
		key := suffixAfterPrefix(pdu.Name, oidCDataONUMAC)
		if key == "" {
			continue
		}
		if mac := formatMAC(pdu.Value); mac != "" {
			ensure(key).MACAddress = mac
		}
	}

	for _, pdu := range statuses {
		key := suffixAfterPrefix(pdu.Name, oidCDataONUStatus)
		if key == "" {
			continue
		}
		if val, ok := pduInt64(pdu); ok {
			ensure(key).Status = mapEPONStatus(val)
		}
	}

	for _, pdu := range distances {
		key := suffixAfterPrefix(pdu.Name, oidCDataONUDistance)
		if key == "" {
			continue
		}
		if val, ok := pduInt64(pdu); ok && val > 0 {
			d := uint32(val)
			ensure(key).DistanceM = &d
		}
	}

	for _, pdu := range regSecs {
		key := suffixAfterPrefix(pdu.Name, oidCDataONURegisterSec)
		if key == "" {
			continue
		}
		if val, ok := pduInt64(pdu); ok && val >= 0 {
			secs := uint64(val)
			ensure(key).OLTUptimeSec = &secs
		}
	}

	for _, pdu := range rxPowers {
		key := firstSegment(suffixAfterPrefix(pdu.Name, oidCDataONURxPower))
		if key == "" {
			continue
		}
		if val, ok := pduInt64(pdu); ok {
			if dbm := validOpticalDBm(float64(val) / 100.0); dbm != nil {
				ensure(key).RxPowerDBm = dbm
			}
		}
	}

	for _, pdu := range txPowers {
		key := firstSegment(suffixAfterPrefix(pdu.Name, oidCDataONUTxPower))
		if key == "" {
			continue
		}
		if val, ok := pduInt64(pdu); ok {
			if dbm := validOpticalDBm(float64(val) / 100.0); dbm != nil {
				ensure(key).TxPowerDBm = dbm
			}
		}
	}

	for _, pdu := range temps {
		key := firstSegment(suffixAfterPrefix(pdu.Name, oidCDataONUTemp))
		if key == "" {
			continue
		}
		if val, ok := pduInt64(pdu); ok && val > -4000 && val < 15000 {
			t := roundTwo(float64(val) / 100.0)
			ensure(key).TemperatureC = &t
		}
	}

	out := make([]PolledONU, 0, len(byKey))
	for _, item := range byKey {
		if item.Status != StatusOnline {
			item.OLTUptimeSec = nil
		}
		out = append(out, *item)
	}
	sortPolledONUs(out)
	return out
}

func parseHiosoONUs(macs, statuses, names, distances, txPowers, rxPowers, temps []gosnmp.SnmpPDU) []PolledONU {
	byKey := make(map[string]*PolledONU)
	ensure := func(key string) *PolledONU {
		item, ok := byKey[key]
		if !ok {
			item = &PolledONU{ONUKey: key, Status: StatusUnknown}
			if pon, num, ok := parseHiosoIndex(key); ok {
				item.PONPort = pon
				item.ONUNumber = num
			}
			byKey[key] = item
		}
		return item
	}

	for _, pdu := range macs {
		key := suffixAfterPrefix(pdu.Name, oidHiosoONUMAC)
		if key == "" {
			continue
		}
		if mac := formatMAC(pdu.Value); mac != "" {
			ensure(key).MACAddress = mac
		}
	}

	for _, pdu := range statuses {
		key := suffixAfterPrefix(pdu.Name, oidHiosoONUStatus)
		if key == "" {
			continue
		}
		if val, ok := pduInt64(pdu); ok {
			ensure(key).Status = mapEPONStatus(val)
		}
	}

	for _, pdu := range names {
		key := suffixAfterPrefix(pdu.Name, oidHiosoONUName)
		if key == "" {
			continue
		}
		name := strings.TrimSpace(pduStringValue(pdu))
		if !strings.EqualFold(name, "NA") {
			ensure(key).OLTName = name
		}
	}

	for _, pdu := range distances {
		key := suffixAfterPrefix(pdu.Name, oidHiosoONUDistance)
		if key == "" {
			continue
		}
		if val, ok := pduInt64(pdu); ok && val > 0 {
			d := uint32(val)
			ensure(key).DistanceM = &d
		}
	}

	for _, pdu := range txPowers {
		key := suffixAfterPrefix(pdu.Name, oidHiosoONUTxPower)
		if key == "" {
			continue
		}
		if val, ok := pduFloat64(pdu); ok {
			if dbm := validOpticalDBm(val); dbm != nil {
				ensure(key).TxPowerDBm = dbm
			}
		}
	}

	for _, pdu := range rxPowers {
		key := suffixAfterPrefix(pdu.Name, oidHiosoONURxPower)
		if key == "" {
			continue
		}
		if val, ok := pduFloat64(pdu); ok {
			if dbm := validOpticalDBm(val); dbm != nil {
				ensure(key).RxPowerDBm = dbm
			}
		}
	}

	for _, pdu := range temps {
		key := suffixAfterPrefix(pdu.Name, oidHiosoONUTemp)
		if key == "" {
			continue
		}
		if val, ok := pduFloat64(pdu); ok && val > -40 && val < 150 {
			t := roundTwo(val)
			ensure(key).TemperatureC = &t
		}
	}

	out := make([]PolledONU, 0, len(byKey))
	for _, item := range byKey {
		out = append(out, *item)
	}
	sortPolledONUs(out)
	return out
}

func sortPolledONUs(items []PolledONU) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].PONPort != items[j].PONPort {
			return items[i].PONPort < items[j].PONPort
		}
		if items[i].ONUNumber != items[j].ONUNumber {
			return items[i].ONUNumber < items[j].ONUNumber
		}
		return items[i].ONUKey < items[j].ONUKey
	})
}

func mapEPONStatus(code int64) Status {
	switch code {
	case 1:
		return StatusOnline
	case 2:
		return StatusOffline
	default:
		return StatusUnknown
	}
}

func parseCDataLabel(label string) (string, uint32, bool) {
	matches := cdataLabelPattern.FindStringSubmatch(strings.TrimSpace(label))
	if len(matches) != 3 {
		return "", 0, false
	}
	num, err := strconv.ParseUint(matches[2], 10, 32)
	if err != nil {
		return "", 0, false
	}
	return matches[1], uint32(num), true
}

func decodeCDataIndex(key string) (string, uint32, bool) {
	idx, err := strconv.ParseUint(key, 10, 64)
	if err != nil {
		return "", 0, false
	}
	pon := ((idx >> 12) & 0x0f) + 1
	onu := uint32(idx & 0xfff)
	return fmt.Sprintf("0/1/%d", pon), onu, true
}

func parseHiosoIndex(key string) (string, uint32, bool) {
	parts := strings.Split(key, ".")
	if len(parts) != 3 {
		return "", 0, false
	}
	num, err := strconv.ParseUint(parts[2], 10, 32)
	if err != nil {
		return "", 0, false
	}
	return parts[0] + "/" + parts[1], uint32(num), true
}

func suffixAfterPrefix(oid, prefix string) string {
	trimmedOID := strings.TrimPrefix(oid, ".")
	trimmedPrefix := strings.TrimPrefix(prefix, ".") + "."
	if !strings.HasPrefix(trimmedOID, trimmedPrefix) {
		return ""
	}
	return strings.TrimPrefix(trimmedOID, trimmedPrefix)
}

func firstSegment(s string) string {
	seg, _, _ := strings.Cut(s, ".")
	return seg
}

func formatMAC(raw any) string {
	switch val := raw.(type) {
	case []byte:
		if len(val) == 6 {
			return joinMACBytes(val)
		}
		return normalizeMACString(string(val))
	case string:
		return normalizeMACString(val)
	default:
		return ""
	}
}

func normalizeMACString(s string) string {
	cleaned := strings.NewReplacer(":", "", "-", "", ".", "", " ", "").Replace(strings.TrimSpace(s))
	if len(cleaned) == 12 {
		if decoded, err := hex.DecodeString(cleaned); err == nil && len(decoded) == 6 {
			return joinMACBytes(decoded)
		}
	}
	if len(s) == 6 {
		return joinMACBytes([]byte(s))
	}
	return ""
}

func joinMACBytes(b []byte) string {
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", b[0], b[1], b[2], b[3], b[4], b[5])
}

func validOpticalDBm(v float64) *float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < -55.0 || v > 20.0 {
		return nil
	}
	rounded := roundTwo(v)
	return &rounded
}

func roundTwo(v float64) float64 {
	return math.Round(v*100) / 100
}

func pduStringValue(pdu gosnmp.SnmpPDU) string {
	switch val := pdu.Value.(type) {
	case string:
		return strings.TrimSpace(val)
	case []byte:
		return strings.TrimSpace(string(val))
	default:
		return ""
	}
}

func pduInt64(pdu gosnmp.SnmpPDU) (int64, bool) {
	switch val := pdu.Value.(type) {
	case int:
		return int64(val), true
	case int64:
		return val, true
	case uint:
		return int64(val), true
	case uint32:
		return int64(val), true
	case uint64:
		return int64(val), true
	case []byte:
		parsed, err := strconv.ParseInt(strings.TrimSpace(string(val)), 10, 64)
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func pduFloat64(pdu gosnmp.SnmpPDU) (float64, bool) {
	switch val := pdu.Value.(type) {
	case float64:
		return val, true
	case float32:
		return float64(val), true
	case int:
		return float64(val), true
	case int64:
		return float64(val), true
	case uint32:
		return float64(val), true
	case uint64:
		return float64(val), true
	case []byte:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(string(val)), 64)
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}
