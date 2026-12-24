package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/metrics"
	"nmsjaringanku/backend/internal/nocreport"
)

func wantReportableInterfaces(c *gin.Context) bool {
	v := strings.ToLower(strings.TrimSpace(c.Query("reportable")))
	return v == "1" || v == "true" || v == "yes"
}

func filterReportableInterfaces(items []metrics.InterfaceInfo) []metrics.InterfaceInfo {
	out := make([]metrics.InterfaceInfo, 0, len(items))
	for _, item := range items {
		if nocreport.IsReportableInterfaceName(item.Name) {
			out = append(out, item)
		}
	}
	return out
}

func (s *Server) listInterfaces(c *gin.Context) {
	items, err := s.listInterfaceRows(c.Request.Context(), 0)
	if err != nil {
		s.internalError(c, "failed to list interfaces", err)
		return
	}
	if wantReportableInterfaces(c) {
		items = filterReportableInterfaces(items)
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (s *Server) listDeviceInterfaces(c *gin.Context) {
	id, ok := parseDeviceID(c)
	if !ok {
		return
	}
	if _, err := s.devices.Get(c.Request.Context(), id); err != nil {
		s.writeStoreError(c, err)
		return
	}

	items, err := s.listInterfaceRows(c.Request.Context(), id)
	if err != nil {
		s.internalError(c, "failed to list device interfaces", err)
		return
	}
	if wantReportableInterfaces(c) {
		items = filterReportableInterfaces(items)
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (s *Server) listInterfaceRows(ctx context.Context, deviceID int64) ([]metrics.InterfaceInfo, error) {
	if s.interfaces == nil {
		return []metrics.InterfaceInfo{}, nil
	}
	return s.interfaces.List(ctx, deviceID)
}

func (s *Server) listDeviceTraffic(c *gin.Context) {
	id, ok := parseDeviceID(c)
	if !ok {
		return
	}

	filter, ok := parseMetricHistoryFilter(c)
	if !ok {
		return
	}

	name := strings.TrimSpace(c.Query("interface"))
	if len([]rune(name)) > 128 {
		writeError(c, http.StatusBadRequest, "invalid_interface", "Parameter interface tidak valid.", map[string]string{
			"interface": "Maksimal 128 karakter.",
		})
		return
	}

	if _, err := s.devices.Get(c.Request.Context(), id); err != nil {
		s.writeStoreError(c, err)
		return
	}

	var points []metrics.TrafficPoint
	if name == "" {
		// Without an interface filter, use the device-wide aggregate so virtual
		// interfaces (bridge/vlan) don't double count their member ports.
		if s.metrics == nil {
			c.JSON(http.StatusOK, gin.H{"data": []metrics.TrafficPoint{}})
			return
		}
		items, err := s.metrics.History(c.Request.Context(), id, filter)
		if err != nil {
			s.internalError(c, "failed to load device traffic", err)
			return
		}
		points = make([]metrics.TrafficPoint, 0, len(items))
		for _, item := range items {
			var rxBps, txBps uint64
			if item.RxBps != nil {
				rxBps = *item.RxBps
			}
			if item.TxBps != nil {
				txBps = *item.TxBps
			}
			points = append(points, metrics.TrafficPoint{
				RecordedAt: item.RecordedAt,
				RxBps:      rxBps,
				TxBps:      txBps,
			})
		}
	} else {
		if s.interfaces == nil {
			c.JSON(http.StatusOK, gin.H{"data": []metrics.TrafficPoint{}})
			return
		}
		var err error
		points, err = s.interfaces.Traffic(c.Request.Context(), id, name, filter)
		if err != nil {
			s.internalError(c, "failed to load device traffic", err)
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": points})
}
