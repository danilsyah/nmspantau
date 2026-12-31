package collector

import (
	"context"
	"math"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"

	"nmsjaringanku/backend/internal/device"
)

const (
	oidSysUpTime = "1.3.6.1.2.1.1.3.0"

	oidHRProcessorLoad    = "1.3.6.1.2.1.25.3.3.1.2"
	oidHRStorageType      = "1.3.6.1.2.1.25.2.3.1.2"
	oidHRStorageAllocUnit = "1.3.6.1.2.1.25.2.3.1.4"
	oidHRStorageSize      = "1.3.6.1.2.1.25.2.3.1.5"
	oidHRStorageUsed      = "1.3.6.1.2.1.25.2.3.1.6"
	oidHRStorageRAM       = "1.3.6.1.2.1.25.2.1.2"

	oidIFType        = "1.3.6.1.2.1.2.2.1.3"
	oidIFDescr       = "1.3.6.1.2.1.2.2.1.2"
	oidIFName        = "1.3.6.1.2.1.31.1.1.1.1"
	oidIFInOctets    = "1.3.6.1.2.1.2.2.1.10"
	oidIFOutOctets   = "1.3.6.1.2.1.2.2.1.16"
	oidIFOperStatus  = "1.3.6.1.2.1.2.2.1.8"
	oidIFHCInOctets  = "1.3.6.1.2.1.31.1.1.1.6"
	oidIFHCOutOctets = "1.3.6.1.2.1.31.1.1.1.10"

	ifTypeSoftwareLoopback = 24
)

type SNMPPoller struct {
	timeout time.Duration
}

func NewSNMPPoller(timeout time.Duration) *SNMPPoller {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &SNMPPoller{timeout: timeout}
}

func (p *SNMPPoller) Poll(ctx context.Context, dev device.Device) Sample {
	now := time.Now().UTC()
	if dev.SNMPVersion == device.SNMPv3 {
		return Sample{
			RecordedAt: now,
			Reachable:  false,
			PacketLoss: floatPtr(100),
			Message:    "SNMP v3 polling is not supported yet",
		}
	}
	if net.ParseIP(dev.IPAddress) == nil || dev.SNMPPort < 1 || dev.SNMPPort > 65535 || strings.TrimSpace(dev.SNMPCommunity) == "" {
		return Sample{
			RecordedAt: now,
			Reachable:  false,
			PacketLoss: floatPtr(100),
			Message:    "invalid SNMP target configuration",
		}
	}

	timeout := p.timeout
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining > 0 && remaining < timeout {
			timeout = remaining
		}
	}

	client := &gosnmp.GoSNMP{
		Target:    dev.IPAddress,
		Port:      uint16(dev.SNMPPort),
		Community: dev.SNMPCommunity,
		Version:   gosnmp.Version2c,
		Timeout:   timeout,
		Retries:   2,
		MaxOids:   10,
		Context:   ctx,
	}

	start := time.Now()
	if err := client.Connect(); err != nil {
		return Sample{
			RecordedAt: now,
			Reachable:  false,
			PacketLoss: floatPtr(100),
			Message:    err.Error(),
		}
	}
	defer func() { _ = client.Close() }()

	packet, err := client.Get([]string{oidSysUpTime})
	latency := time.Since(start).Milliseconds()
	if err != nil || packet.Error != gosnmp.NoError {
		msg := "snmp request error"
		if err != nil {
			msg = err.Error()
		} else {
			msg = packet.Error.String()
		}
		return Sample{
			RecordedAt: now,
			Reachable:  false,
			PacketLoss: floatPtr(100),
			Message:    msg,
		}
	}

	sample := Sample{
		RecordedAt: now,
		Reachable:  true,
		LatencyMS:  int64Ptr(latency),
		PacketLoss: floatPtr(0),
	}
	if len(packet.Variables) > 0 {
		if ticks, ok := pduUint64(packet.Variables[0]); ok {
			sample.UptimeSeconds = uint64Ptr(ticks / 100)
		}
	}

	if cpuPDUs, err := client.BulkWalkAll(oidHRProcessorLoad); err == nil {
		sample.CPUUsage = parseCPUUsage(cpuPDUs)
	}

	storageTypes, errTypes := client.BulkWalkAll(oidHRStorageType)
	storageUnits, _ := client.BulkWalkAll(oidHRStorageAllocUnit)
	storageSizes, _ := client.BulkWalkAll(oidHRStorageSize)
	storageUsed, _ := client.BulkWalkAll(oidHRStorageUsed)
	if errTypes == nil {
		sample.MemUsage = parseMemoryUsage(storageTypes, storageUnits, storageSizes, storageUsed)
	}

	ifTypes, _ := client.BulkWalkAll(oidIFType)
	names, _ := client.BulkWalkAll(oidIFName)
	if len(names) == 0 {
		names, _ = client.BulkWalkAll(oidIFDescr)
	}
	hcIn, errHCIn := client.BulkWalkAll(oidIFHCInOctets)
	hcOut, errHCOut := client.BulkWalkAll(oidIFHCOutOctets)
	inPDUs, outPDUs := hcIn, hcOut
	if errHCIn != nil || errHCOut != nil || (len(hcIn) == 0 && len(hcOut) == 0) {
		in32, errIn := client.BulkWalkAll(oidIFInOctets)
		out32, errOut := client.BulkWalkAll(oidIFOutOctets)
		if errIn == nil && errOut == nil {
			inPDUs, outPDUs = in32, out32
		}
	}

	sample.Interfaces = collectInterfaceOctets(ifTypes, names, inPDUs, outPDUs)
	operStatus, _ := client.BulkWalkAll(oidIFOperStatus)
	applyInterfaceStatus(sample.Interfaces, names, operStatus)
	sample.IfInOctets, sample.IfOutOctets = sumInterfaceSamples(sample.Interfaces)

	return sample
}

func parseCPUUsage(pdus []gosnmp.SnmpPDU) *float64 {
	var (
		total float64
		count int
	)
	for _, pdu := range pdus {
		val, ok := pduUint64(pdu)
		if !ok || val > 100 {
			continue
		}
		total += float64(val)
		count++
	}
	if count == 0 {
		return nil
	}
	return floatPtr(roundTwoDecimals(total / float64(count)))
}

type storageEntry struct {
	isRAM bool
	unit  uint64
	size  uint64
	used  uint64
}

func parseMemoryUsage(types, units, sizes, used []gosnmp.SnmpPDU) *float64 {
	entries := make(map[string]*storageEntry)
	ensure := func(idx string) *storageEntry {
		e, ok := entries[idx]
		if !ok {
			e = &storageEntry{unit: 1}
			entries[idx] = e
		}
		return e
	}

	for _, pdu := range types {
		idx := lastOIDIndex(pdu.Name)
		if idx == "" {
			continue
		}
		oidVal := strings.TrimPrefix(pduString(pdu), ".")
		if oidVal == oidHRStorageRAM {
			ensure(idx).isRAM = true
		}
	}
	for _, pdu := range units {
		idx := lastOIDIndex(pdu.Name)
		if idx == "" {
			continue
		}
		if val, ok := pduUint64(pdu); ok && val > 0 {
			ensure(idx).unit = val
		}
	}
	for _, pdu := range sizes {
		idx := lastOIDIndex(pdu.Name)
		if idx == "" {
			continue
		}
		if val, ok := pduUint64(pdu); ok {
			ensure(idx).size = val
		}
	}
	for _, pdu := range used {
		idx := lastOIDIndex(pdu.Name)
		if idx == "" {
			continue
		}
		if val, ok := pduUint64(pdu); ok {
			ensure(idx).used = val
		}
	}

	var (
		totalSize float64
		totalUsed float64
	)
	for _, entry := range entries {
		if !entry.isRAM || entry.size == 0 {
			continue
		}
		totalSize += float64(entry.size) * float64(entry.unit)
		totalUsed += float64(entry.used) * float64(entry.unit)
	}
	if totalSize <= 0 {
		return nil
	}

	pct := math.Min(100, math.Max(0, (totalUsed/totalSize)*100))
	return floatPtr(roundTwoDecimals(pct))
}

// collectInterfaceOctets groups counter PDUs by OID index and resolves each
// index to ifName/ifDescr. Loopback interfaces are excluded from traffic.
func collectInterfaceOctets(ifTypes, names, inPDUs, outPDUs []gosnmp.SnmpPDU) []InterfaceSample {
	loopback := make(map[string]bool)
	for _, pdu := range ifTypes {
		idx := lastOIDIndex(pdu.Name)
		if idx == "" {
			continue
		}
		if val, ok := pduUint64(pdu); ok && val == ifTypeSoftwareLoopback {
			loopback[idx] = true
		}
	}

	namesByIndex := make(map[string]string)
	for _, pdu := range names {
		idx := lastOIDIndex(pdu.Name)
		if idx == "" {
			continue
		}
		if name := pduString(pdu); name != "" {
			namesByIndex[idx] = name
		}
	}

	byIndex := make(map[string]*InterfaceSample)
	order := make([]string, 0)
	ensure := func(idx string) *InterfaceSample {
		item, ok := byIndex[idx]
		if !ok {
			item = &InterfaceSample{}
			byIndex[idx] = item
			order = append(order, idx)
		}
		return item
	}

	for _, pdu := range inPDUs {
		idx := lastOIDIndex(pdu.Name)
		if idx == "" || loopback[idx] {
			continue
		}
		if val, ok := pduUint64(pdu); ok {
			ensure(idx).InOctets = uint64Ptr(val)
		}
	}
	for _, pdu := range outPDUs {
		idx := lastOIDIndex(pdu.Name)
		if idx == "" || loopback[idx] {
			continue
		}
		if val, ok := pduUint64(pdu); ok {
			ensure(idx).OutOctets = uint64Ptr(val)
		}
	}

	result := make([]InterfaceSample, 0, len(order))
	for _, idx := range order {
		item := *byIndex[idx]
		item.Name = namesByIndex[idx]
		if item.Name == "" {
			item.Name = "if" + idx
		}
		if item.Name != "" {
			result = append(result, item)
		}
	}
	return result
}

// applyInterfaceStatus resolves ifOperStatus indexes to interface names and
// annotates the samples already collected from the same device.
func applyInterfaceStatus(samples []InterfaceSample, names, operPDUs []gosnmp.SnmpPDU) {
	for i := range samples {
		samples[i].Status = InterfaceUnknown
	}

	namesByIndex := make(map[string]string)
	for _, pdu := range names {
		idx := lastOIDIndex(pdu.Name)
		if idx == "" {
			continue
		}
		if name := pduString(pdu); name != "" {
			namesByIndex[idx] = name
		}
	}

	statuses := make(map[string]string)
	for _, pdu := range operPDUs {
		idx := lastOIDIndex(pdu.Name)
		value, ok := pduUint64(pdu)
		if idx == "" || !ok {
			continue
		}
		state := InterfaceUnknown
		switch value {
		case 1: // up
			state = InterfaceUp
		case 2, 5, 6, 7: // down, dormant, notPresent, lowerLayerDown
			state = InterfaceDown
		}
		name := namesByIndex[idx]
		if name == "" {
			name = "if" + idx
		}
		statuses[name] = state
	}

	for i := range samples {
		if state, ok := statuses[samples[i].Name]; ok {
			samples[i].Status = state
		}
	}
}

func sumInterfaceOctets(ifTypes, inPDUs, outPDUs []gosnmp.SnmpPDU) (*uint64, *uint64) {
	return sumInterfaceSamples(collectInterfaceOctets(ifTypes, nil, inPDUs, outPDUs))
}

func sumInterfaceSamples(samples []InterfaceSample) (*uint64, *uint64) {
	var (
		inSum  uint64
		outSum uint64
		hasIn  bool
		hasOut bool
	)
	for _, sample := range samples {
		if sample.InOctets != nil {
			inSum += *sample.InOctets
			hasIn = true
		}
		if sample.OutOctets != nil {
			outSum += *sample.OutOctets
			hasOut = true
		}
	}
	var inPtr, outPtr *uint64
	if hasIn {
		inPtr = &inSum
	}
	if hasOut {
		outPtr = &outSum
	}
	return inPtr, outPtr
}

func lastOIDIndex(oid string) string {
	trimmed := strings.Trim(oid, ".")
	if trimmed == "" {
		return ""
	}
	pos := strings.LastIndexByte(trimmed, '.')
	if pos < 0 || pos == len(trimmed)-1 {
		return ""
	}
	return trimmed[pos+1:]
}

func pduUint64(pdu gosnmp.SnmpPDU) (uint64, bool) {
	switch val := pdu.Value.(type) {
	case uint64:
		return val, true
	case uint32:
		return uint64(val), true
	case uint:
		return uint64(val), true
	case int:
		if val < 0 {
			return 0, false
		}
		return uint64(val), true
	case int64:
		if val < 0 {
			return 0, false
		}
		return uint64(val), true
	case []byte:
		parsed, err := strconv.ParseUint(strings.TrimSpace(string(val)), 10, 64)
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseUint(strings.TrimSpace(val), 10, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func pduString(pdu gosnmp.SnmpPDU) string {
	switch val := pdu.Value.(type) {
	case string:
		return strings.TrimSpace(val)
	case []byte:
		return strings.TrimSpace(string(val))
	default:
		return ""
	}
}
