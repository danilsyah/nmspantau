package httpapi

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/alert"
	"nmsjaringanku/backend/internal/anomaly"
	"nmsjaringanku/backend/internal/appsettings"
	"nmsjaringanku/backend/internal/device"
	"nmsjaringanku/backend/internal/metrics"
	"nmsjaringanku/backend/internal/mikrotikcheck"
	"nmsjaringanku/backend/internal/oltonu"
	"nmsjaringanku/backend/internal/ping"
	"nmsjaringanku/backend/internal/snmpcheck"
	"nmsjaringanku/backend/internal/tggateway"
	"nmsjaringanku/backend/internal/wagateway"
)

type Server struct {
	devices     device.Store
	metrics     metrics.Store
	interfaces  metrics.InterfaceStore
	pings       ping.Store
	oltonus     oltonu.Store
	oltPoller   oltonu.Poller
	alerts      alert.Store
	anomalies   anomaly.Store
	appSettings appsettings.Store
	whatsapp    wagateway.Store
	waNotifier  *alert.WANotifier
	telegram    tggateway.Store
	tgNotifier  *alert.TelegramNotifier
	db          *sql.DB
	logger      *slog.Logger
	checker     snmpcheck.Checker
	mikrotik    mikrotikcheck.Checker
}

func New(devices device.Store, metricStore metrics.Store, interfaceStore metrics.InterfaceStore, pingStore ping.Store, db *sql.DB, logger *slog.Logger, checker snmpcheck.Checker, mikrotik mikrotikcheck.Checker) *Server {
	if metricStore == nil && db != nil {
		metricStore = metrics.NewMySQLStore(db)
	}
	if interfaceStore == nil && db != nil {
		interfaceStore = metrics.NewMySQLInterfaceStore(db)
	}
	if pingStore == nil && db != nil {
		pingStore = ping.NewMySQLStore(db)
	}
	var onuStore oltonu.Store
	if db != nil {
		onuStore = oltonu.NewMySQLStore(db)
	}
	var alertStore alert.Store
	var anomalyStore anomaly.Store
	var appSettingsStore appsettings.Store
	var whatsappStore wagateway.Store
	var waNotifier *alert.WANotifier
	var telegramStore tggateway.Store
	var tgNotifier *alert.TelegramNotifier
	if db != nil {
		alertStore = alert.NewMySQLStore(db)
		anomalyStore = anomaly.NewMySQLStore(db)
		appSettingsStore = appsettings.NewMySQLStore(db)
		whatsappStore = wagateway.NewMySQLStore(db)
		waNotifier = alert.NewWANotifier(whatsappStore, "", "", "", 5*time.Second).WithBrand(appSettingsStore)
		telegramStore = tggateway.NewMySQLStore(db)
		tgNotifier = alert.NewTelegramNotifier(telegramStore, "", "", "", 5*time.Second).WithBrand(appSettingsStore)
	}
	if checker == nil {
		checker = snmpcheck.New(5 * time.Second)
	}
	if mikrotik == nil {
		mikrotik = mikrotikcheck.New(5 * time.Second)
	}
	return &Server{
		devices:     devices,
		metrics:     metricStore,
		interfaces:  interfaceStore,
		pings:       pingStore,
		oltonus:     onuStore,
		oltPoller:   oltonu.NewSNMPPoller(40 * time.Second),
		alerts:      alertStore,
		anomalies:   anomalyStore,
		appSettings: appSettingsStore,
		whatsapp:    whatsappStore,
		waNotifier:  waNotifier,
		telegram:    telegramStore,
		tgNotifier:  tgNotifier,
		db:          db,
		logger:      logger,
		checker:     checker,
		mikrotik:    mikrotik,
	}
}

func (s *Server) WithOLTONUs(store oltonu.Store, poller oltonu.Poller) *Server {
	if store != nil {
		s.oltonus = store
	}
	if poller != nil {
		s.oltPoller = poller
	}
	return s
}

func (s *Server) WithAlerts(store alert.Store) *Server {
	if store != nil {
		s.alerts = store
	}
	return s
}

func (s *Server) WithAnomalies(store anomaly.Store) *Server {
	if store != nil {
		s.anomalies = store
	}
	return s
}

func (s *Server) WithWhatsApp(store wagateway.Store, notifier *alert.WANotifier) *Server {
	if store != nil {
		s.whatsapp = store
	}
	if notifier != nil {
		s.waNotifier = notifier
	}
	return s
}

func (s *Server) WithTelegram(store tggateway.Store, notifier *alert.TelegramNotifier) *Server {
	if store != nil {
		s.telegram = store
	}
	if notifier != nil {
		s.tgNotifier = notifier
	}
	return s
}

func (s *Server) WithAppSettings(store appsettings.Store) *Server {
	if store != nil {
		s.appSettings = store
	}
	return s
}

func (s *Server) Router() http.Handler {
	router := gin.New()
	router.Use(gin.Recovery(), s.requestLogger())

	router.GET("/healthz", s.health)

	v1 := router.Group("/api/v1")
	v1.GET("/devices", s.listDevices)
	v1.POST("/devices", s.createDevice)
	v1.GET("/devices/:id", s.getDevice)
	v1.PUT("/devices/:id", s.updateDevice)
	v1.DELETE("/devices/:id", s.deleteDevice)
	v1.POST("/devices/:id/test-connection", s.testDeviceConnection)
	v1.GET("/devices/:id/metrics", s.listDeviceMetrics)
	v1.GET("/devices/:id/metrics/latest", s.getLatestDeviceMetric)
	v1.GET("/devices/:id/interfaces", s.listDeviceInterfaces)
	v1.GET("/devices/:id/traffic", s.listDeviceTraffic)
	v1.GET("/devices/:id/ping", s.listDevicePingChecks)
	v1.GET("/devices/:id/onus", s.listDeviceONUs)
	v1.POST("/devices/:id/onus/sync", s.syncDeviceONUs)
	v1.PATCH("/devices/:id/onus/:onuId", s.updateONUAlias)
	v1.GET("/onus", s.listAllONUs)
	v1.GET("/interfaces", s.listInterfaces)
	v1.GET("/metrics/latest", s.listLatestMetrics)
	v1.GET("/metrics/traffic", s.listTraffic)
	v1.GET("/alerts", s.listAlerts)
	v1.GET("/anomalies", s.listAnomalies)
	v1.GET("/settings/branding", s.getBrandingSettings)
	v1.PUT("/settings/branding", s.updateBrandingSettings)
	v1.GET("/settings/whatsapp", s.getWhatsAppSettings)
	v1.PUT("/settings/whatsapp", s.updateWhatsAppSettings)
	v1.POST("/settings/whatsapp/test", s.testWhatsAppGateway)
	v1.GET("/settings/telegram", s.getTelegramSettings)
	v1.PUT("/settings/telegram", s.updateTelegramSettings)
	v1.POST("/settings/telegram/test", s.testTelegramGateway)
	v1.GET("/ping/health", s.listPingHealth)
	v1.GET("/ping/health/devices", s.listDevicePingHealth)
	v1.GET("/ping/checks", s.listPingChecks)

	return router
}

func (s *Server) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	if err := s.db.PingContext(ctx); err != nil {
		s.logger.Error("health check failed", "error", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (s *Server) requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		s.logger.Info("http request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
			"client_ip", c.ClientIP(),
		)
	}
}
