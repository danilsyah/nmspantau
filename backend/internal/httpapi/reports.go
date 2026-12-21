package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/alert"
	"nmsjaringanku/backend/internal/appsettings"
	"nmsjaringanku/backend/internal/nocreport"
)

func parseNOCReportFilter(c *gin.Context) (nocreport.Filter, map[string]string) {
	fields := make(map[string]string)
	filter := nocreport.Filter{
		Mode: nocreport.ModeMonthly,
	}

	if raw := strings.TrimSpace(c.Query("mode")); raw != "" {
		filter.Mode = nocreport.Mode(raw)
		if !filter.Mode.Valid() {
			fields["mode"] = "Gunakan range, monthly, atau yearly."
		}
	}
	filter.From = strings.TrimSpace(c.Query("from"))
	filter.To = strings.TrimSpace(c.Query("to"))

	if raw := strings.TrimSpace(c.Query("year")); raw != "" {
		y, err := strconv.Atoi(raw)
		if err != nil || y < 2020 || y > 2100 {
			fields["year"] = "Gunakan tahun yang valid (2020–2100)."
		} else {
			filter.Year = y
		}
	}
	if raw := strings.TrimSpace(c.Query("month")); raw != "" {
		m, err := strconv.Atoi(raw)
		if err != nil || m < 1 || m > 12 {
			fields["month"] = "Gunakan bulan 1 hingga 12."
		} else {
			filter.Month = m
		}
	}
	if raw := strings.TrimSpace(c.Query("deviceId")); raw != "" && raw != "0" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 1 {
			fields["deviceId"] = "Gunakan ID perangkat yang valid."
		} else {
			filter.DeviceID = id
		}
	}
	if filter.DeviceID > 0 {
		iface := strings.TrimSpace(c.Query("interfaceName"))
		if iface == "" {
			iface = strings.TrimSpace(c.Query("iface"))
		}
		if len(iface) > 128 {
			fields["interfaceName"] = "Nama interface maksimal 128 karakter."
		} else {
			filter.InterfaceName = iface
		}
	}

	if len(fields) == 0 {
		if _, err := nocreport.ResolvePeriod(filter, time.Now().UTC()); err != nil {
			fields["period"] = err.Error()
		}
	}
	return filter, fields
}

func (s *Server) getNOCReport(c *gin.Context) {
	filter, fields := parseNOCReportFilter(c)
	if len(fields) > 0 {
		writeError(c, http.StatusBadRequest, "invalid_report_filter", "Parameter laporan tidak valid.", fields)
		return
	}
	if s.nocReports == nil {
		writeError(c, http.StatusServiceUnavailable, "reports_unavailable", "Layanan laporan NOC belum tersedia.", nil)
		return
	}

	report, err := s.nocReports.Generate(c.Request.Context(), filter)
	if err != nil {
		s.internalError(c, "failed to generate noc report", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": report})
}

func (s *Server) downloadNOCReportCSV(c *gin.Context) {
	filter, fields := parseNOCReportFilter(c)
	if len(fields) > 0 {
		writeError(c, http.StatusBadRequest, "invalid_report_filter", "Parameter laporan tidak valid.", fields)
		return
	}
	if s.nocReports == nil {
		writeError(c, http.StatusServiceUnavailable, "reports_unavailable", "Layanan laporan NOC belum tersedia.", nil)
		return
	}

	report, err := s.nocReports.Generate(c.Request.Context(), filter)
	if err != nil {
		s.internalError(c, "failed to generate noc report csv", err)
		return
	}
	csvBytes, err := nocreport.RenderCSV(report)
	if err != nil {
		s.internalError(c, "failed to render noc report csv", err)
		return
	}

	filename := fmt.Sprintf("laporan-noc-%s-%s.csv", report.Period.FromDate, report.Period.ToDate)
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", csvBytes)
}

func (s *Server) sendNOCReportSummary(c *gin.Context) {
	filter, fields := parseNOCReportFilter(c)
	if len(fields) > 0 {
		writeError(c, http.StatusBadRequest, "invalid_report_filter", "Parameter laporan tidak valid.", fields)
		return
	}
	if s.nocReports == nil {
		writeError(c, http.StatusServiceUnavailable, "reports_unavailable", "Layanan laporan NOC belum tersedia.", nil)
		return
	}

	ctx := c.Request.Context()
	report, err := s.nocReports.Generate(ctx, filter)
	if err != nil {
		s.internalError(c, "failed to generate noc report for delivery", err)
		return
	}

	brand := appsettings.DefaultBrandName
	if s.appSettings != nil {
		if settings, err := s.appSettings.Get(ctx); err == nil {
			brand = settings.EffectiveBrandName()
		}
	}

	message := nocreport.BuildSummaryMessage(report, brand, time.Now().UTC())
	event := alert.Event{Message: message}

	sentWA := false
	sentTG := false
	var waErr, tgErr string

	if s.waNotifier != nil {
		err := s.waNotifier.Send(ctx, event)
		switch {
		case errors.Is(err, alert.ErrNotConfigured):
		case err != nil:
			waErr = err.Error()
		default:
			sentWA = true
		}
	}
	if s.tgNotifier != nil {
		err := s.tgNotifier.Send(ctx, event)
		switch {
		case errors.Is(err, alert.ErrNotConfigured):
		case err != nil:
			tgErr = err.Error()
		default:
			sentTG = true
		}
	}

	if !sentWA && !sentTG {
		detail := "Belum ada kanal WhatsApp atau Telegram yang aktif/terkonfigurasi."
		if waErr != "" || tgErr != "" {
			detail = strings.TrimSpace(strings.Join([]string{waErr, tgErr}, "; "))
		}
		writeError(c, http.StatusBadGateway, "report_delivery_failed", detail, nil)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"sentWa":       sentWA,
			"sentTelegram": sentTG,
			"waError":      waErr,
			"tgError":      tgErr,
		},
	})
}
