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
	"nmsjaringanku/backend/internal/nocreport"
	"nmsjaringanku/backend/internal/noctask"
	"nmsjaringanku/backend/internal/oltonu"
	"nmsjaringanku/backend/internal/ping"
	"nmsjaringanku/backend/internal/rbac"
	"nmsjaringanku/backend/internal/snmpcheck"
	"nmsjaringanku/backend/internal/subscribers"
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
	subscribers subscribers.Store
	nocReports  nocreport.Store
	nocTasks    noctask.Store
	alerts      alert.Store
	anomalies   anomaly.Store
	appSettings appsettings.Store
	whatsapp    wagateway.Store
	waNotifier  *alert.WANotifier
	telegram    tggateway.Store
	tgNotifier  *alert.TelegramNotifier
	rbac        rbac.Store
	sessionTTL  time.Duration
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
	var subscriberStore subscribers.Store
	var nocReportStore nocreport.Store
	var nocTaskStore noctask.Store
	if db != nil {
		onuStore = oltonu.NewMySQLStore(db)
		subscriberStore = subscribers.NewMySQLStore(db)
		nocReportStore = nocreport.NewMySQLStore(db)
		nocTaskStore = noctask.NewMySQLStore(db)
	}
	var alertStore alert.Store
	var anomalyStore anomaly.Store
	var appSettingsStore appsettings.Store
	var whatsappStore wagateway.Store
	var waNotifier *alert.WANotifier
	var telegramStore tggateway.Store
	var tgNotifier *alert.TelegramNotifier
	var rbacStore rbac.Store
	if db != nil {
		alertStore = alert.NewMySQLStore(db)
		anomalyStore = anomaly.NewMySQLStore(db)
		appSettingsStore = appsettings.NewMySQLStore(db)
		whatsappStore = wagateway.NewMySQLStore(db)
		waNotifier = alert.NewWANotifier(whatsappStore, "", "", "", 5*time.Second).WithBrand(appSettingsStore)
		telegramStore = tggateway.NewMySQLStore(db)
		tgNotifier = alert.NewTelegramNotifier(telegramStore, "", "", "", 5*time.Second).WithBrand(appSettingsStore)
		rbacStore = rbac.NewMySQLStore(db)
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
		subscribers: subscriberStore,
		nocReports:  nocReportStore,
		nocTasks:    nocTaskStore,
		alerts:      alertStore,
		anomalies:   anomalyStore,
		appSettings: appSettingsStore,
		whatsapp:    whatsappStore,
		waNotifier:  waNotifier,
		telegram:    telegramStore,
		tgNotifier:  tgNotifier,
		rbac:        rbacStore,
		sessionTTL:  7 * 24 * time.Hour,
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

func (s *Server) WithSubscribers(store subscribers.Store) *Server {
	if store != nil {
		s.subscribers = store
	}
	return s
}

func (s *Server) WithNOCReports(store nocreport.Store) *Server {
	if store != nil {
		s.nocReports = store
	}
	return s
}

func (s *Server) invalidateNOCReportCache() {
	if cache, ok := s.nocReports.(interface{ InvalidateCache() }); ok {
		cache.InvalidateCache()
	}
}

func (s *Server) WithNOCTasks(store noctask.Store) *Server {
	if store != nil {
		s.nocTasks = store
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

func (s *Server) WithRBAC(store rbac.Store) *Server {
	if store != nil {
		s.rbac = store
	}
	return s
}

func (s *Server) WithSessionTTL(ttl time.Duration) *Server {
	if ttl > 0 {
		s.sessionTTL = ttl
	}
	return s
}

func (s *Server) Router() http.Handler {
	router := gin.New()
	router.Use(gin.Recovery(), s.requestLogger())

	router.GET("/healthz", s.health)

	v1 := router.Group("/api/v1")
	v1.POST("/auth/login", s.login)
	v1.GET("/auth/me", s.authorize(""), s.me)
	v1.POST("/auth/logout", s.logout)

	v1.GET("/users", s.authorize(rbac.PermissionUsersView), s.listUsers)
	v1.POST("/users", s.authorize(rbac.PermissionUsersManage), s.createUser)
	v1.PUT("/users/:id", s.authorize(rbac.PermissionUsersManage), s.updateUser)
	v1.DELETE("/users/:id", s.authorize(rbac.PermissionUsersManage), s.deleteUser)

	v1.GET("/roles", s.authorize(rbac.PermissionRolesView), s.listRoles)
	v1.POST("/roles", s.authorize(rbac.PermissionRolesManage), s.createRole)
	v1.PUT("/roles/:id", s.authorize(rbac.PermissionRolesManage), s.updateRole)
	v1.DELETE("/roles/:id", s.authorize(rbac.PermissionRolesManage), s.deleteRole)
	v1.GET("/permissions", s.authorize(rbac.PermissionRolesView), s.listPermissions)

	v1.GET("/devices", s.authorize(rbac.PermissionDevicesView), s.listDevices)
	v1.POST("/devices", s.authorize(rbac.PermissionDevicesManage), s.createDevice)
	v1.GET("/devices/:id", s.authorize(rbac.PermissionDevicesView), s.getDevice)
	v1.PUT("/devices/:id", s.authorize(rbac.PermissionDevicesManage), s.updateDevice)
	v1.PATCH("/devices/:id/uplink", s.authorize(rbac.PermissionDevicesManage), s.updateDeviceUplink)
	v1.DELETE("/devices/:id", s.authorize(rbac.PermissionDevicesManage), s.deleteDevice)
	v1.POST("/devices/:id/test-connection", s.authorize(rbac.PermissionDevicesManage), s.testDeviceConnection)
	v1.GET("/devices/:id/metrics", s.authorize(rbac.PermissionDevicesView), s.listDeviceMetrics)
	v1.GET("/devices/:id/metrics/latest", s.authorize(rbac.PermissionDevicesView), s.getLatestDeviceMetric)
	v1.GET("/devices/:id/interfaces", s.authorize(rbac.PermissionDevicesView), s.listDeviceInterfaces)
	v1.GET("/devices/:id/traffic", s.authorize(rbac.PermissionDevicesView), s.listDeviceTraffic)
	v1.GET("/devices/:id/ping", s.authorize(rbac.PermissionDevicesView), s.listDevicePingChecks)
	v1.GET("/devices/:id/onus", s.authorize(rbac.PermissionOnusView), s.listDeviceONUs)
	v1.POST("/devices/:id/onus/sync", s.authorize(rbac.PermissionOnusManage), s.syncDeviceONUs)
	v1.PATCH("/devices/:id/onus/:onuId", s.authorize(rbac.PermissionOnusManage), s.updateONUAlias)
	v1.POST("/devices/:id/onus/:onuId/archive", s.authorize(rbac.PermissionOnusManage), s.archiveONU)
	v1.POST("/devices/:id/onus/:onuId/restore", s.authorize(rbac.PermissionOnusManage), s.restoreONU)
	v1.GET("/onus", s.authorize(rbac.PermissionOnusView), s.listAllONUs)
	v1.GET("/interfaces", s.authorize(rbac.PermissionDevicesView), s.listInterfaces)
	v1.GET("/metrics/latest", s.authorize(rbac.PermissionDashboardView), s.listLatestMetrics)
	v1.GET("/metrics/traffic", s.authorize(rbac.PermissionDashboardView), s.listTraffic)
	v1.GET("/alerts", s.authorize(rbac.PermissionAlertsView), s.listAlerts)
	v1.GET("/anomalies", s.authorize(rbac.PermissionAnomaliesView), s.listAnomalies)
	v1.GET("/subscribers", s.authorize(rbac.PermissionSubscribersView), s.listSubscribers)
	v1.GET("/subscribers/summary", s.authorize(rbac.PermissionDashboardView), s.getSubscribersSummary)
	v1.GET("/reports/noc", s.authorize(rbac.PermissionReportsView), s.getNOCReport)
	v1.GET("/reports/noc/csv", s.authorize(rbac.PermissionReportsView), s.downloadNOCReportCSV)
	v1.POST("/reports/noc/send", s.authorize(rbac.PermissionReportsView), s.sendNOCReportSummary)
	v1.GET("/tasks", s.authorize(rbac.PermissionTasksView), s.listNOCTasks)
	v1.GET("/tasks/summary", s.authorize(rbac.PermissionDashboardView), s.getNOCTaskSummary)
	v1.POST("/tasks", s.authorize(rbac.PermissionTasksManage), s.createNOCTask)
	v1.PUT("/tasks/:id", s.authorize(rbac.PermissionTasksManage), s.updateNOCTask)
	v1.PATCH("/tasks/:id/move", s.authorize(rbac.PermissionTasksManage), s.moveNOCTask)
	v1.DELETE("/tasks/:id", s.authorize(rbac.PermissionTasksManage), s.deleteNOCTask)
	v1.GET("/settings/app-name", s.getAppName)
	v1.GET("/settings/branding", s.authorize(rbac.PermissionSettingsView), s.getBrandingSettings)
	v1.PUT("/settings/branding", s.authorize(rbac.PermissionSettingsMgmt), s.updateBrandingSettings)
	v1.GET("/settings/subscriber-alerts", s.authorize(rbac.PermissionSettingsView), s.getSubscriberAlertSettings)
	v1.PUT("/settings/subscriber-alerts", s.authorize(rbac.PermissionSettingsMgmt), s.updateSubscriberAlertSettings)
	v1.GET("/settings/onu-maintenance", s.authorize(rbac.PermissionSettingsView), s.getONUMaintenanceSettings)
	v1.PUT("/settings/onu-maintenance", s.authorize(rbac.PermissionSettingsMgmt), s.updateONUMaintenanceSettings)
	v1.GET("/settings/whatsapp", s.authorize(rbac.PermissionSettingsView), s.getWhatsAppSettings)
	v1.PUT("/settings/whatsapp", s.authorize(rbac.PermissionSettingsMgmt), s.updateWhatsAppSettings)
	v1.POST("/settings/whatsapp/test", s.authorize(rbac.PermissionSettingsMgmt), s.testWhatsAppGateway)
	v1.GET("/settings/telegram", s.authorize(rbac.PermissionSettingsView), s.getTelegramSettings)
	v1.PUT("/settings/telegram", s.authorize(rbac.PermissionSettingsMgmt), s.updateTelegramSettings)
	v1.POST("/settings/telegram/test", s.authorize(rbac.PermissionSettingsMgmt), s.testTelegramGateway)
	v1.GET("/ping/health", s.authorize(rbac.PermissionDashboardView), s.listPingHealth)
	v1.GET("/ping/health/devices", s.authorize(rbac.PermissionDashboardView), s.listDevicePingHealth)
	v1.GET("/ping/checks", s.authorize(rbac.PermissionDashboardView), s.listPingChecks)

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
