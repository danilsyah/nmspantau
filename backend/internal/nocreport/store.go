package nocreport

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"nmsjaringanku/backend/internal/device"
)

const (
	DefaultRollupRetentionDays = 365 * 3 // 3 years

	defaultReportCacheTTL        = 30 * time.Second
	defaultReportCacheMaxEntries = 64
	defaultAsyncRefreshCooldown  = 2 * time.Minute
	defaultAsyncRefreshTimeout   = 30 * time.Second
)

type Store interface {
	RefreshRollups(ctx context.Context, daysBack int) error
	PruneRollupsBefore(ctx context.Context, cutoffDate time.Time) error
	Generate(ctx context.Context, filter Filter) (Report, error)
}

type cachedReport struct {
	report    Report
	expiresAt time.Time
}

type MySQLStore struct {
	db    *sql.DB
	nowFn func() time.Time

	cacheTTL        time.Duration
	cacheMaxEntries int
	cacheMu         sync.RWMutex
	cache           map[string]cachedReport

	refreshCooldown time.Duration
	refreshTimeout  time.Duration
	refreshMu       sync.Mutex
	refreshInFlight bool
	lastRefreshAt   time.Time
	refreshFn       func(ctx context.Context, daysBack int) error
	refreshWG       sync.WaitGroup
}

func NewMySQLStore(db *sql.DB) *MySQLStore {
	s := &MySQLStore{
		db:              db,
		nowFn:           func() time.Time { return time.Now().UTC() },
		cacheTTL:        defaultReportCacheTTL,
		cacheMaxEntries: defaultReportCacheMaxEntries,
		cache:           make(map[string]cachedReport),
		refreshCooldown: defaultAsyncRefreshCooldown,
		refreshTimeout:  defaultAsyncRefreshTimeout,
	}
	s.refreshFn = s.RefreshRollups
	return s
}

// InvalidateCache clears cached NOC reports so subsequent requests reflect
// recent configuration or task mutations immediately.
func (s *MySQLStore) InvalidateCache() {
	s.cacheMu.Lock()
	clear(s.cache)
	s.cacheMu.Unlock()
}

func reportCacheKey(period ResolvedPeriod, deviceID int64, interfaceName string) string {
	return fmt.Sprintf("%s|%s|%s|%s|%d|%s",
		period.Mode,
		period.GroupBy,
		period.FromDate,
		period.ToDate,
		deviceID,
		strings.ToLower(strings.TrimSpace(interfaceName)),
	)
}

func (s *MySQLStore) getCachedReport(key string, now time.Time) (Report, bool) {
	if s.cacheTTL <= 0 {
		return Report{}, false
	}
	s.cacheMu.RLock()
	entry, ok := s.cache[key]
	s.cacheMu.RUnlock()
	if !ok || !now.Before(entry.expiresAt) {
		return Report{}, false
	}
	return entry.report, true
}

func (s *MySQLStore) putCachedReport(key string, report Report, now time.Time) {
	if s.cacheTTL <= 0 {
		return
	}
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	if s.cache == nil {
		s.cache = make(map[string]cachedReport)
	}
	maxEntries := s.cacheMaxEntries
	if maxEntries <= 0 {
		maxEntries = defaultReportCacheMaxEntries
	}
	if len(s.cache) >= maxEntries {
		for k, v := range s.cache {
			if !now.Before(v.expiresAt) {
				delete(s.cache, k)
			}
		}
		if len(s.cache) >= maxEntries {
			clear(s.cache)
		}
	}
	s.cache[key] = cachedReport{
		report:    report,
		expiresAt: now.Add(s.cacheTTL),
	}
}

// triggerBackgroundRefresh schedules at most one non-blocking rollup refresh
// per refreshCooldown so HTTP report requests stay sub-50ms while keeping
// today's numbers fresh between collector background ticks.
func (s *MySQLStore) triggerBackgroundRefresh(now time.Time) bool {
	if s.refreshFn == nil {
		return false
	}
	s.refreshMu.Lock()
	if s.refreshInFlight || (!s.lastRefreshAt.IsZero() && now.Sub(s.lastRefreshAt) < s.refreshCooldown) {
		s.refreshMu.Unlock()
		return false
	}
	s.refreshInFlight = true
	fn := s.refreshFn
	timeout := s.refreshTimeout
	if timeout <= 0 {
		timeout = defaultAsyncRefreshTimeout
	}
	s.refreshWG.Add(1)
	s.refreshMu.Unlock()

	go func() {
		defer s.refreshWG.Done()
		bgCtx, cancel := context.WithTimeout(context.Background(), timeout)
		err := fn(bgCtx, 1)
		cancel()

		s.refreshMu.Lock()
		s.refreshInFlight = false
		s.lastRefreshAt = s.nowFn().UTC()
		s.refreshMu.Unlock()

		if err == nil {
			s.InvalidateCache()
		}
	}()
	return true
}

// RefreshRollups aggregates raw telemetry for the most recent daysBack WIB days
// into daily rollup tables so monthly/yearly reports stay fast and tiny.
func (s *MySQLStore) RefreshRollups(ctx context.Context, daysBack int) error {
	if daysBack < 1 {
		daysBack = 1
	}
	nowWIB := s.nowFn().In(jakarta)
	startWIB := time.Date(nowWIB.Year(), nowWIB.Month(), nowWIB.Day(), 0, 0, 0, 0, jakarta).AddDate(0, 0, -(daysBack - 1))
	startUTC := startWIB.UTC()
	lookbackUTC := startUTC.Add(-10 * time.Minute)

	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO daily_device_rollups (
			day_date, device_id, sample_count, reachable_count,
			down_count, downtime_seconds,
			avg_latency_ms, max_latency_ms, avg_packet_loss,
			avg_rx_bps, max_rx_bps, avg_tx_bps, max_tx_bps
		)
		WITH ordered AS (
			SELECT
				device_id,
				recorded_at,
				DATE(recorded_at + INTERVAL 7 HOUR) AS day_date,
				reachable,
				latency_ms,
				packet_loss,
				rx_bps,
				tx_bps,
				SUM(CASE WHEN reachable = 1 THEN 1 ELSE 0 END) OVER (PARTITION BY device_id ORDER BY recorded_at ASC, id ASC) AS run_grp,
				LAG(reachable) OVER (PARTITION BY device_id ORDER BY recorded_at ASC, id ASC) AS prev_reachable,
				LEAD(recorded_at) OVER (PARTITION BY device_id ORDER BY recorded_at ASC, id ASC) AS next_recorded_at
			FROM network_metrics
			WHERE recorded_at >= ?
		),
		run_lengths AS (
			SELECT
				device_id,
				run_grp,
				COUNT(*) AS fail_streak
			FROM ordered
			WHERE reachable = 0
			GROUP BY device_id, run_grp
		),
		annotated AS (
			SELECT
				o.device_id,
				o.recorded_at,
				o.day_date,
				o.reachable,
				o.latency_ms,
				o.packet_loss,
				o.rx_bps,
				o.tx_bps,
				o.prev_reachable,
				o.next_recorded_at,
				COALESCE(rl.fail_streak, 0) AS fail_streak
			FROM ordered o
			LEFT JOIN run_lengths rl
			  ON o.reachable = 0 AND rl.device_id = o.device_id AND rl.run_grp = o.run_grp
		)
		SELECT day_date,
		       device_id,
		       COUNT(*) AS sample_count,
		       SUM(CASE WHEN reachable THEN 1 ELSE 0 END) AS reachable_count,
		       SUM(CASE WHEN reachable = 0 AND fail_streak >= 3 AND (prev_reachable IS NULL OR prev_reachable = 1) THEN 1 ELSE 0 END) AS down_count,
		       SUM(CASE WHEN reachable = 0 AND fail_streak >= 3 THEN LEAST(GREATEST(COALESCE(TIMESTAMPDIFF(SECOND, recorded_at, next_recorded_at), 30), 1), 120) ELSE 0 END) AS downtime_seconds,
		       AVG(latency_ms) AS avg_latency_ms,
		       MAX(latency_ms) AS max_latency_ms,
		       AVG(packet_loss) AS avg_packet_loss,
		       CAST(AVG(rx_bps) AS UNSIGNED) AS avg_rx_bps,
		       MAX(rx_bps) AS max_rx_bps,
		       CAST(AVG(tx_bps) AS UNSIGNED) AS avg_tx_bps,
		       MAX(tx_bps) AS max_tx_bps
		FROM annotated
		WHERE recorded_at >= ?
		GROUP BY day_date, device_id
		ON DUPLICATE KEY UPDATE
		    sample_count = VALUES(sample_count),
		    reachable_count = VALUES(reachable_count),
		    down_count = VALUES(down_count),
		    downtime_seconds = VALUES(downtime_seconds),
		    avg_latency_ms = VALUES(avg_latency_ms),
		    max_latency_ms = VALUES(max_latency_ms),
		    avg_packet_loss = VALUES(avg_packet_loss),
		    avg_rx_bps = VALUES(avg_rx_bps),
		    max_rx_bps = VALUES(max_rx_bps),
		    avg_tx_bps = VALUES(avg_tx_bps),
		    max_tx_bps = VALUES(max_tx_bps)`,
		lookbackUTC, startUTC,
	); err != nil {
		return fmt.Errorf("refresh daily device rollups: %w", err)
	}

	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO daily_ping_rollups (
			day_date, device_id, target_key, target_name, target_host,
			check_count, reachable_count, avg_latency_ms, max_latency_ms, avg_packet_loss
		)
		SELECT DATE(p.recorded_at + INTERVAL 7 HOUR) AS day_date,
		       p.device_id,
		       p.target_key,
		       MAX(p.target_name) AS target_name,
		       MAX(p.target_host) AS target_host,
		       COUNT(*) AS check_count,
		       SUM(CASE WHEN p.reachable THEN 1 ELSE 0 END) AS reachable_count,
		       AVG(p.avg_latency_ms) AS avg_latency_ms,
		       MAX(p.max_latency_ms) AS max_latency_ms,
		       AVG(p.packet_loss) AS avg_packet_loss
		FROM ping_checks p
		INNER JOIN rtrwnet_devices d ON d.id = p.device_id
		WHERE d.device_type = 'router'
		  AND p.recorded_at >= ?
		GROUP BY DATE(p.recorded_at + INTERVAL 7 HOUR), p.device_id, p.target_key
		ON DUPLICATE KEY UPDATE
		    target_name = VALUES(target_name),
		    target_host = VALUES(target_host),
		    check_count = VALUES(check_count),
		    reachable_count = VALUES(reachable_count),
		    avg_latency_ms = VALUES(avg_latency_ms),
		    max_latency_ms = VALUES(max_latency_ms),
		    avg_packet_loss = VALUES(avg_packet_loss)`,
		startUTC,
	); err != nil {
		return fmt.Errorf("refresh daily ping rollups: %w", err)
	}

	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO daily_subscriber_rollups (
			day_date, device_id, sample_count,
			avg_pppoe, max_pppoe, avg_hotspot, max_hotspot, avg_total, max_total
		)
		SELECT DATE(recorded_at + INTERVAL 7 HOUR) AS day_date,
		       device_id,
		       COUNT(*) AS sample_count,
		       AVG(pppoe_count) AS avg_pppoe,
		       MAX(pppoe_count) AS max_pppoe,
		       AVG(hotspot_count) AS avg_hotspot,
		       MAX(hotspot_count) AS max_hotspot,
		       AVG(total_count) AS avg_total,
		       MAX(total_count) AS max_total
		FROM subscriber_counts
		WHERE recorded_at >= ?
		GROUP BY DATE(recorded_at + INTERVAL 7 HOUR), device_id
		ON DUPLICATE KEY UPDATE
		    sample_count = VALUES(sample_count),
		    avg_pppoe = VALUES(avg_pppoe),
		    max_pppoe = VALUES(max_pppoe),
		    avg_hotspot = VALUES(avg_hotspot),
		    max_hotspot = VALUES(max_hotspot),
		    avg_total = VALUES(avg_total),
		    max_total = VALUES(max_total)`,
		startUTC,
	); err != nil {
		return fmt.Errorf("refresh daily subscriber rollups: %w", err)
	}

	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO daily_interface_rollups (
			day_date, device_id, interface_name, sample_count,
			avg_rx_bps, max_rx_bps, avg_tx_bps, max_tx_bps
		)
		SELECT DATE(recorded_at + INTERVAL 7 HOUR) AS day_date,
		       device_id,
		       interface_name,
		       COUNT(*) AS sample_count,
		       CAST(AVG(COALESCE(rx_bps, 0)) AS UNSIGNED) AS avg_rx_bps,
		       MAX(COALESCE(rx_bps, 0)) AS max_rx_bps,
		       CAST(AVG(COALESCE(tx_bps, 0)) AS UNSIGNED) AS avg_tx_bps,
		       MAX(COALESCE(tx_bps, 0)) AS max_tx_bps
		FROM network_interface_metrics
		WHERE recorded_at >= ?
		  AND (
		        LOWER(interface_name) LIKE 'ether%'
		     OR LOWER(interface_name) LIKE 'sfp%'
		     OR LOWER(interface_name) LIKE 'qsfp%'
		     OR LOWER(interface_name) LIKE 'combo%'
		     OR LOWER(interface_name) LIKE 'ge%'
		     OR LOWER(interface_name) LIKE 'xge%'
		     OR LOWER(interface_name) LIKE 'gpon%'
		     OR LOWER(interface_name) LIKE 'epon%'
		     OR LOWER(interface_name) LIKE 'pon%'
		     OR LOWER(interface_name) LIKE 'eth%'
		     OR LOWER(interface_name) LIKE 'wlan%'
		     OR LOWER(interface_name) LIKE 'wifi%'
		     OR LOWER(interface_name) LIKE 'gigabit%'
		     OR LOWER(interface_name) LIKE 'fastethernet%'
		     OR LOWER(interface_name) LIKE 'tengig%'
		     OR LOWER(interface_name) LIKE 'port%'
		     OR LOWER(interface_name) LIKE 'vlan%'
		     OR LOWER(interface_name) LIKE 'bridge%'
		      )
		  AND LOWER(interface_name) NOT LIKE '<pppoe-%'
		  AND LOWER(interface_name) NOT LIKE 'pppoe-%'
		  AND LOWER(interface_name) NOT LIKE '%vpn%'
		  AND LOWER(interface_name) NOT LIKE 'lo%'
		GROUP BY DATE(recorded_at + INTERVAL 7 HOUR), device_id, interface_name
		ON DUPLICATE KEY UPDATE
		    sample_count = VALUES(sample_count),
		    avg_rx_bps = VALUES(avg_rx_bps),
		    max_rx_bps = VALUES(max_rx_bps),
		    avg_tx_bps = VALUES(avg_tx_bps),
		    max_tx_bps = VALUES(max_tx_bps)`,
		startUTC,
	); err != nil {
		return fmt.Errorf("refresh daily interface rollups: %w", err)
	}

	return nil
}

func (s *MySQLStore) PruneRollupsBefore(ctx context.Context, cutoffDate time.Time) error {
	cutoff := cutoffDate.In(jakarta).Format("2006-01-02")
	for _, table := range []string{"daily_device_rollups", "daily_ping_rollups", "daily_subscriber_rollups", "daily_interface_rollups"} {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE day_date < ?`, cutoff); err != nil {
			return fmt.Errorf("prune %s: %w", table, err)
		}
	}
	return nil
}

func (s *MySQLStore) Generate(ctx context.Context, filter Filter) (Report, error) {
	now := s.nowFn().UTC()
	period, err := ResolvePeriod(filter, now)
	if err != nil {
		return Report{}, err
	}

	// Never block HTTP report requests on raw-table rollup aggregation.
	// Collector refreshes rollups every 5m, and we also kick a throttled
	// non-blocking refresh when today's window is requested.
	todayStr := now.In(jakarta).Format("2006-01-02")
	if period.FromDate <= todayStr && period.ToDate >= todayStr {
		s.triggerBackgroundRefresh(now)
	}

	interfaceName := strings.TrimSpace(filter.InterfaceName)
	if filter.DeviceID <= 0 {
		interfaceName = ""
	}

	cacheKey := reportCacheKey(period, filter.DeviceID, interfaceName)
	if cached, ok := s.getCachedReport(cacheKey, now); ok {
		return cached, nil
	}

	deviceName := ""
	var configuredUplinks []string
	availableInterfaces := make([]string, 0)
	if filter.DeviceID > 0 {
		var rawUplink string
		_ = s.db.QueryRowContext(ctx,
			`SELECT name, uplink_interface FROM rtrwnet_devices WHERE id = ?`,
			filter.DeviceID,
		).Scan(&deviceName, &rawUplink)
		configuredUplinks = device.ParseUplinkInterfaces(rawUplink)
	}

	newBucketHelper := func() (map[string]*bucketAcc, func(string) *bucketAcc) {
		m := make(map[string]*bucketAcc)
		ensure := func(dayStr string) *bucketAcc {
			key := dayStr
			if period.GroupBy == "month" && len(dayStr) >= 7 {
				key = dayStr[:7]
			}
			acc := m[key]
			if acc == nil {
				acc = &bucketAcc{key: key}
				m[key] = acc
			}
			return acc
		}
		return m, ensure
	}

	var (
		internet        InternetQuality
		traffic         TrafficSummary
		sub             SubscriberQuality
		rawStab         stabilityScanResult
		tasks           TaskSummary
		deviceDowntimes []DeviceDowntimeReport
		physIfaces      []string

		internetBuckets, ensureInternetBucket = newBucketHelper()
		trafficBuckets, ensureTrafficBucket   = newBucketHelper()
		subBuckets, ensureSubBucket           = newBucketHelper()

		internetDays = make(map[string]struct{})
		trafficDays  = make(map[string]struct{})

		firstErr error
		errMu    sync.Mutex
	)

	queryCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	recordErr := func(e error) {
		if e == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = e
			cancel()
		}
		errMu.Unlock()
	}

	var wg sync.WaitGroup
	wg.Add(6)

	go func() {
		defer wg.Done()
		res, qErr := s.loadDeviceDowntimes(queryCtx, period, filter.DeviceID)
		if qErr != nil {
			recordErr(qErr)
			return
		}
		deviceDowntimes = res
	}()

	go func() {
		defer wg.Done()
		res, qErr := s.loadDeviceAndPingMetrics(queryCtx, period, filter.DeviceID, ensureInternetBucket, func(d string) {
			if d != "" {
				internetDays[d] = struct{}{}
			}
		})
		if qErr != nil {
			recordErr(qErr)
			return
		}
		internet = res
	}()

	go func() {
		defer wg.Done()
		res, qErr := s.resolveAndLoadTraffic(
			queryCtx, period, filter.DeviceID, deviceName, interfaceName, configuredUplinks,
			ensureTrafficBucket,
			func(d string) {
				if d != "" {
					trafficDays[d] = struct{}{}
				}
			},
		)
		if qErr != nil {
			recordErr(qErr)
			return
		}
		traffic = res
	}()

	go func() {
		defer wg.Done()
		res, qErr := s.loadSubscriberAndONUMetrics(queryCtx, period, filter.DeviceID, ensureSubBucket)
		if qErr != nil {
			recordErr(qErr)
			return
		}
		sub = res
	}()

	go func() {
		defer wg.Done()
		res, qErr := s.scanStabilityAlerts(queryCtx, period, filter.DeviceID)
		if qErr != nil {
			recordErr(qErr)
			return
		}
		rawStab = res
	}()

	go func() {
		defer wg.Done()
		res, qErr := s.loadTaskSummary(queryCtx, period, filter.DeviceID, now)
		if qErr != nil {
			recordErr(qErr)
			return
		}
		tasks = res
	}()

	if filter.DeviceID > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ifaces, lErr := s.loadPhysicalInterfaces(queryCtx, filter.DeviceID); lErr == nil {
				physIfaces = ifaces
			}
		}()
	}

	wg.Wait()
	if firstErr != nil {
		return Report{}, firstErr
	}
	if len(physIfaces) > 0 {
		availableInterfaces = physIfaces
	}

	seriesMap, ensureBucket := newBucketHelper()
	mergeBucketMap(seriesMap, internetBuckets)
	mergeBucketMap(seriesMap, trafficBuckets)
	mergeBucketMap(seriesMap, subBuckets)

	activeDaySet := make(map[string]struct{}, len(internetDays)+len(trafficDays)+len(rawStab.activeDays))
	for d := range internetDays {
		activeDaySet[d] = struct{}{}
	}
	for d := range trafficDays {
		activeDaySet[d] = struct{}{}
	}

	stab := s.finalizeStabilityMetrics(ctx, filter.DeviceID, rawStab, ensureBucket, activeDaySet, sub)

	series := finalizeSeries(seriesMap, period.GroupBy)
	health := ComputeHealthScore(internet, sub, stab, stab.ActiveDays)

	report := Report{
		Period:              period,
		DeviceID:            filter.DeviceID,
		DeviceName:          deviceName,
		InterfaceName:       interfaceName,
		AvailableInterfaces: availableInterfaces,
		Health:              health,
		Internet:            internet,
		Subscribers:         sub,
		Stability:           stab,
		Traffic:             traffic,
		Tasks:               tasks,
		DeviceDowntimes:     deviceDowntimes,
		Series:              series,
		GeneratedAt:         now,
	}
	s.putCachedReport(cacheKey, report, now)
	return report, nil
}

func mergeBucketMap(dst, src map[string]*bucketAcc) {
	for k, s := range src {
		d := dst[k]
		if d == nil {
			copyVal := *s
			dst[k] = &copyVal
			continue
		}
		d.samples += s.samples
		d.reachable += s.reachable
		d.pingChecks += s.pingChecks
		d.pingLatSum += s.pingLatSum
		d.pingLatWeight += s.pingLatWeight
		d.pingLossSum += s.pingLossSum
		d.devLatSum += s.devLatSum
		d.devLatSamples += s.devLatSamples
		d.subDays += s.subDays
		d.avgPPPoESum += s.avgPPPoESum
		if s.maxPPPoE > d.maxPPPoE {
			d.maxPPPoE = s.maxPPPoE
		}
		d.avgHotspotSum += s.avgHotspotSum
		if s.maxHotspot > d.maxHotspot {
			d.maxHotspot = s.maxHotspot
		}
		d.rxSum += s.rxSum
		d.rxDays += s.rxDays
		d.txSum += s.txSum
		d.txDays += s.txDays
		d.incidents += s.incidents
	}
}

type bucketAcc struct {
	key            string
	samples        int
	reachable      int
	pingChecks     int
	pingLatSum     float64
	pingLatWeight  int
	pingLossSum    float64
	devLatSum      float64
	devLatSamples  int
	subDays        int
	avgPPPoESum    float64
	maxPPPoE       int
	avgHotspotSum  float64
	maxHotspot     int
	rxSum          float64
	rxDays         int
	txSum          float64
	txDays         int
	incidents      int
}

func (s *MySQLStore) loadDeviceAndPingMetrics(
	ctx context.Context,
	period ResolvedPeriod,
	deviceID int64,
	ensureBucket func(string) *bucketAcc,
	markActiveDay func(string),
) (InternetQuality, error) {
	devQuery := `
		SELECT DATE_FORMAT(day_date, '%Y-%m-%d'),
		       SUM(sample_count), SUM(reachable_count),
		       SUM(COALESCE(avg_latency_ms, 0) * sample_count),
		       SUM(CASE WHEN avg_latency_ms IS NOT NULL THEN sample_count ELSE 0 END),
		       MAX(max_latency_ms)
		FROM daily_device_rollups
		WHERE day_date >= ? AND day_date <= ?`
	devArgs := []any{period.FromDate, period.ToDate}
	if deviceID > 0 {
		devQuery += ` AND device_id = ?`
		devArgs = append(devArgs, deviceID)
	}
	devQuery += ` GROUP BY day_date ORDER BY day_date ASC`

	rows, err := s.db.QueryContext(ctx, devQuery, devArgs...)
	if err != nil {
		return InternetQuality{}, fmt.Errorf("query daily device rollups: %w", err)
	}
	defer rows.Close()

	var (
		totalSamples   int
		totalReachable int
		devLatWeighted float64
		devLatWeight   int
		devMaxLat      float64
		hasDevMaxLat   bool
	)

	for rows.Next() {
		var (
			day       string
			samples   int
			reachable int
			latSum    float64
			latCnt    int
			maxLat    sql.NullFloat64
		)
		if err := rows.Scan(&day, &samples, &reachable, &latSum, &latCnt, &maxLat); err != nil {
			return InternetQuality{}, fmt.Errorf("scan daily device rollup: %w", err)
		}
		markActiveDay(day)
		acc := ensureBucket(day)
		acc.samples += samples
		acc.reachable += reachable
		acc.devLatSum += latSum
		acc.devLatSamples += latCnt
		totalSamples += samples
		totalReachable += reachable
		devLatWeighted += latSum
		devLatWeight += latCnt
		if maxLat.Valid && (!hasDevMaxLat || maxLat.Float64 > devMaxLat) {
			devMaxLat = maxLat.Float64
			hasDevMaxLat = true
		}
	}
	if err := rows.Err(); err != nil {
		return InternetQuality{}, fmt.Errorf("iterate daily device rollups: %w", err)
	}

	// Ping quality by day & target (restricted to Router devices for global reports).
	// Weight avg_latency_ms by reachable_count (since daily AVG excludes NULL
	// unreachable checks) so partial-outage days never skew latency.
	pingQuery := `
		SELECT DATE_FORMAT(p.day_date, '%Y-%m-%d'),
		       d.name,
		       p.target_key, MAX(p.target_name), MAX(p.target_host),
		       SUM(p.check_count), SUM(p.reachable_count),
		       SUM(CASE WHEN p.avg_latency_ms IS NOT NULL THEN p.avg_latency_ms * GREATEST(p.reachable_count, 1) ELSE 0 END),
		       SUM(CASE WHEN p.avg_latency_ms IS NOT NULL THEN GREATEST(p.reachable_count, 1) ELSE 0 END),
		       MAX(p.max_latency_ms),
		       SUM(COALESCE(p.avg_packet_loss, 0) * p.check_count)
		FROM daily_ping_rollups p
		INNER JOIN rtrwnet_devices d ON d.id = p.device_id
		WHERE p.day_date >= ? AND p.day_date <= ?`
	pingArgs := []any{period.FromDate, period.ToDate}
	if deviceID > 0 {
		pingQuery += ` AND p.device_id = ?`
		pingArgs = append(pingArgs, deviceID)
	} else {
		pingQuery += ` AND d.device_type = 'router'`
	}
	pingQuery += ` GROUP BY p.day_date, p.device_id, d.name, p.target_key ORDER BY p.day_date ASC, p.target_key ASC`

	pRows, err := s.db.QueryContext(ctx, pingQuery, pingArgs...)
	if err != nil {
		return InternetQuality{}, fmt.Errorf("query daily ping rollups: %w", err)
	}
	defer pRows.Close()

	type targetAcc struct {
		key       string
		name      string
		host      string
		checks    int
		reachable int
		latSum    float64
		latWeight int
		maxLat    float64
		hasMaxLat bool
		lossSum   float64
	}
	byTarget := make(map[string]*targetAcc)
	pingSourceSet := make(map[string]struct{})

	var (
		totalPingChecks int
		pingLatSum      float64
		pingLatWeight   int
		pingMaxLat      float64
		hasPingMaxLat   bool
		pingLossSum     float64
	)

	for pRows.Next() {
		var (
			day       string
			devName   string
			tKey      string
			tName     string
			tHost     string
			checks    int
			reachable int
			latSum    float64
			latCnt    int
			maxLat    sql.NullFloat64
			lossSum   float64
		)
		if err := pRows.Scan(&day, &devName, &tKey, &tName, &tHost, &checks, &reachable, &latSum, &latCnt, &maxLat, &lossSum); err != nil {
			return InternetQuality{}, fmt.Errorf("scan daily ping rollup: %w", err)
		}
		if devName != "" {
			pingSourceSet[devName] = struct{}{}
		}
		markActiveDay(day)
		acc := ensureBucket(day)
		acc.pingChecks += checks
		acc.pingLatSum += latSum
		acc.pingLatWeight += latCnt
		acc.pingLossSum += lossSum

		tAcc := byTarget[tKey]
		if tAcc == nil {
			tAcc = &targetAcc{key: tKey, name: tName, host: tHost}
			byTarget[tKey] = tAcc
		}
		tAcc.checks += checks
		tAcc.reachable += reachable
		tAcc.latSum += latSum
		tAcc.latWeight += latCnt
		tAcc.lossSum += lossSum
		if maxLat.Valid && (!tAcc.hasMaxLat || maxLat.Float64 > tAcc.maxLat) {
			tAcc.maxLat = maxLat.Float64
			tAcc.hasMaxLat = true
		}

		totalPingChecks += checks
		pingLatSum += latSum
		pingLatWeight += latCnt
		pingLossSum += lossSum
		if maxLat.Valid && (!hasPingMaxLat || maxLat.Float64 > pingMaxLat) {
			pingMaxLat = maxLat.Float64
			hasPingMaxLat = true
		}
	}
	if err := pRows.Err(); err != nil {
		return InternetQuality{}, fmt.Errorf("iterate daily ping rollups: %w", err)
	}

	targets := make([]PingTargetReport, 0, len(byTarget))
	for _, t := range byTarget {
		uptime := 0.0
		if t.checks > 0 {
			uptime = round2(float64(t.reachable) * 100.0 / float64(t.checks))
		}
		var avgLat, maxLat, avgLoss *float64
		if t.latWeight > 0 {
			v := round2(t.latSum / float64(t.latWeight))
			avgLat = &v
		}
		if t.hasMaxLat {
			v := round2(t.maxLat)
			maxLat = &v
		}
		if t.checks > 0 {
			v := round2(t.lossSum / float64(t.checks))
			avgLoss = &v
		}
		targets = append(targets, PingTargetReport{
			TargetKey:     t.key,
			TargetName:    t.name,
			TargetHost:    t.host,
			CheckCount:    t.checks,
			UptimePct:     uptime,
			AvgLatencyMs:  avgLat,
			MaxLatencyMs:  maxLat,
			AvgPacketLoss: avgLoss,
		})
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].TargetName < targets[j].TargetName })

	pingSources := make([]string, 0, len(pingSourceSet))
	for name := range pingSourceSet {
		pingSources = append(pingSources, name)
	}
	sort.Strings(pingSources)

	internet := InternetQuality{
		TotalSamples:    totalSamples,
		TotalPingChecks: totalPingChecks,
		PingSources:     pingSources,
		PingTargets:     targets,
	}
	if totalSamples > 0 {
		v := round2(float64(totalReachable) * 100.0 / float64(totalSamples))
		internet.DeviceUptimePct = &v
	}
	if pingLatWeight > 0 {
		v := round2(pingLatSum / float64(pingLatWeight))
		internet.AvgLatencyMs = &v
	} else if devLatWeight > 0 {
		v := round2(devLatWeighted / float64(devLatWeight))
		internet.AvgLatencyMs = &v
	}
	if hasPingMaxLat {
		v := round2(pingMaxLat)
		internet.MaxLatencyMs = &v
	} else if hasDevMaxLat {
		v := round2(devMaxLat)
		internet.MaxLatencyMs = &v
	}
	if totalPingChecks > 0 {
		v := round2(pingLossSum / float64(totalPingChecks))
		internet.AvgPacketLoss = &v
	}

	return internet, nil
}

func (s *MySQLStore) loadPhysicalInterfaces(ctx context.Context, deviceID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT interface_name FROM (
			SELECT interface_name FROM network_interface_latest WHERE device_id = ?
			UNION
			SELECT interface_name FROM daily_interface_rollups WHERE device_id = ?
		) all_ifaces`,
		deviceID, deviceID,
	)
	if err != nil {
		return nil, fmt.Errorf("list physical interfaces for device %d: %w", deviceID, err)
	}
	defer rows.Close()

	out := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scan physical interface name: %w", err)
		}
		if IsReportableInterfaceName(name) {
			out = append(out, name)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate physical interfaces: %w", err)
	}
	NaturalSortStrings(out)
	return out, nil
}

type uplinkTarget struct {
	deviceID      int64
	deviceName    string
	interfaceName string
}

func containsIfaceFold(list []string, target string) bool {
	low := strings.ToLower(strings.TrimSpace(target))
	if low == "" {
		return false
	}
	for _, item := range list {
		if strings.ToLower(strings.TrimSpace(item)) == low {
			return true
		}
	}
	return false
}

// resolveAndLoadTraffic measures bandwidth strictly from configured or
// auto-detected uplink interface(s) (supporting multiple ISP uplinks per device
// without ever accumulating downlink/switch/OLT transit ports).
func (s *MySQLStore) resolveAndLoadTraffic(
	ctx context.Context,
	period ResolvedPeriod,
	deviceID int64,
	deviceName string,
	interfaceName string,
	configuredUplinks []string,
	ensureBucket func(string) *bucketAcc,
	markActiveDay func(string),
) (TrafficSummary, error) {
	var (
		targets    []uplinkTarget
		sourceMode string
		labels     []string
	)

	if deviceID > 0 {
		switch {
		case interfaceName != "":
			targets = []uplinkTarget{{deviceID: deviceID, deviceName: deviceName, interfaceName: interfaceName}}
			if containsIfaceFold(configuredUplinks, interfaceName) {
				sourceMode = "uplink_configured"
				labels = []string{fmt.Sprintf("Uplink %s · %s", deviceName, interfaceName)}
			} else {
				sourceMode = "interface"
				labels = []string{fmt.Sprintf("%s · %s", deviceName, interfaceName)}
			}
		case len(configuredUplinks) > 0:
			for _, u := range configuredUplinks {
				targets = append(targets, uplinkTarget{deviceID: deviceID, deviceName: deviceName, interfaceName: u})
			}
			sourceMode = "uplink_configured"
			labels = []string{fmt.Sprintf("Uplink %s · %s", deviceName, strings.Join(configuredUplinks, " + "))}
		default:
			if autoIf, err := s.detectAutoUplink(ctx, period, deviceID); err == nil && autoIf != "" {
				targets = []uplinkTarget{{deviceID: deviceID, deviceName: deviceName, interfaceName: autoIf}}
				sourceMode = "uplink_auto"
				labels = []string{fmt.Sprintf("Uplink otomatis %s · %s", deviceName, autoIf)}
			}
		}
	} else {
		// Global report ("Semua Perangkat"): use all configured Router uplinks first,
		// then auto-detect each Router's single primary uplink interface so
		// switch & OLT transit ports are never double-counted.
		dRows, err := s.db.QueryContext(ctx,
			`SELECT id, name, device_type, uplink_interface
			 FROM rtrwnet_devices
			 ORDER BY CASE WHEN device_type = 'router' THEN 0 ELSE 1 END, id ASC`,
		)
		if err != nil {
			return TrafficSummary{}, fmt.Errorf("list devices for uplink traffic resolution: %w", err)
		}
		type devRow struct {
			id         int64
			name       string
			deviceType string
			uplinks    []string
		}
		var routers, others []devRow
		for dRows.Next() {
			var (
				r         devRow
				rawUplink string
			)
			if err := dRows.Scan(&r.id, &r.name, &r.deviceType, &rawUplink); err != nil {
				dRows.Close()
				return TrafficSummary{}, fmt.Errorf("scan device for uplink resolution: %w", err)
			}
			r.uplinks = device.ParseUplinkInterfaces(rawUplink)
			if r.deviceType == "router" {
				routers = append(routers, r)
			} else {
				others = append(others, r)
			}
		}
		if err := dRows.Err(); err != nil {
			dRows.Close()
			return TrafficSummary{}, fmt.Errorf("iterate devices for uplink resolution: %w", err)
		}
		dRows.Close()

		// 1. Configured router uplinks (supports multi-homed ISP uplinks)
		for _, r := range routers {
			if len(r.uplinks) > 0 {
				for _, u := range r.uplinks {
					targets = append(targets, uplinkTarget{deviceID: r.id, deviceName: r.name, interfaceName: u})
				}
				labels = append(labels, fmt.Sprintf("%s (%s)", r.name, strings.Join(r.uplinks, " + ")))
			}
		}
		if len(targets) > 0 {
			sourceMode = "uplink_configured"
		} else {
			// 2. Auto-detect single primary uplink per Router
			for _, r := range routers {
				if autoIf, err := s.detectAutoUplink(ctx, period, r.id); err == nil && autoIf != "" {
					targets = append(targets, uplinkTarget{deviceID: r.id, deviceName: r.name, interfaceName: autoIf})
					labels = append(labels, fmt.Sprintf("%s · %s", r.name, autoIf))
				}
			}
			if len(targets) > 0 {
				sourceMode = "uplink_auto"
			} else {
				// 3. Fallback to any configured non-router uplinks
				for _, r := range others {
					if len(r.uplinks) > 0 {
						for _, u := range r.uplinks {
							targets = append(targets, uplinkTarget{deviceID: r.id, deviceName: r.name, interfaceName: u})
						}
						labels = append(labels, fmt.Sprintf("%s (%s)", r.name, strings.Join(r.uplinks, " + ")))
					}
				}
				if len(targets) > 0 {
					sourceMode = "uplink_configured"
				}
			}
		}
	}

	joinedConfigured := device.JoinUplinkInterfaces(configuredUplinks)

	if len(targets) > 0 {
		traffic, days, err := s.loadMultiInterfaceTraffic(ctx, period, targets, ensureBucket, markActiveDay)
		if err != nil {
			return TrafficSummary{}, err
		}
		if days > 0 || (deviceID > 0 && interfaceName != "") {
			traffic.SourceMode = sourceMode
			traffic.ConfiguredUplink = joinedConfigured
			traffic.ConfiguredUplinks = configuredUplinks
			switch {
			case deviceID > 0:
				traffic.SourceLabel = strings.Join(labels, ", ")
			case sourceMode == "uplink_configured":
				traffic.SourceLabel = "Uplink: " + strings.Join(labels, ", ")
			default:
				traffic.SourceLabel = "Uplink otomatis: " + strings.Join(labels, ", ")
			}
			return traffic, nil
		}
	}

	// Fallback only when no interface rollups exist for historical dates.
	fallback, err := s.loadDeviceFallbackTraffic(ctx, period, deviceID, ensureBucket, markActiveDay)
	if err != nil {
		return TrafficSummary{}, err
	}
	fallback.SourceMode = "device_fallback"
	fallback.ConfiguredUplink = joinedConfigured
	fallback.ConfiguredUplinks = configuredUplinks
	if deviceID > 0 && deviceName != "" {
		fallback.SourceLabel = fmt.Sprintf("Ringkasan perangkat %s", deviceName)
	} else {
		fallback.SourceLabel = "Ringkasan Router (belum ada rollup uplink)"
	}
	return fallback, nil
}

func (s *MySQLStore) detectAutoUplink(ctx context.Context, period ResolvedPeriod, deviceID int64) (string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT interface_name,
		        MAX(max_rx_bps), MAX(max_tx_bps),
		        CAST(AVG(avg_rx_bps) AS UNSIGNED), CAST(AVG(avg_tx_bps) AS UNSIGNED)
		 FROM daily_interface_rollups
		 WHERE device_id = ? AND day_date >= ? AND day_date <= ?
		 GROUP BY interface_name`,
		deviceID, period.FromDate, period.ToDate,
	)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	candidates := make([]UplinkCandidate, 0)
	for rows.Next() {
		var c UplinkCandidate
		if err := rows.Scan(&c.Name, &c.MaxRxBps, &c.MaxTxBps, &c.AvgRxBps, &c.AvgTxBps); err != nil {
			return "", err
		}
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return PickAutoUplinkInterface(candidates), nil
}

func (s *MySQLStore) loadMultiInterfaceTraffic(
	ctx context.Context,
	period ResolvedPeriod,
	targets []uplinkTarget,
	ensureBucket func(string) *bucketAcc,
	markActiveDay func(string),
) (TrafficSummary, int, error) {
	if len(targets) == 0 {
		return TrafficSummary{}, 0, nil
	}

	pairClauses := make([]string, 0, len(targets))
	args := make([]any, 0, len(targets)*2+2)
	for _, t := range targets {
		pairClauses = append(pairClauses, `(device_id = ? AND interface_name = ?)`)
		args = append(args, t.deviceID, t.interfaceName)
	}
	args = append(args, period.FromDate, period.ToDate)

	query := `
		SELECT DATE_FORMAT(day_date, '%Y-%m-%d'),
		       device_id, interface_name,
		       avg_rx_bps, max_rx_bps,
		       avg_tx_bps, max_tx_bps
		FROM daily_interface_rollups
		WHERE (` + strings.Join(pairClauses, ` OR `) + `)
		  AND day_date >= ? AND day_date <= ?
		ORDER BY day_date ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return TrafficSummary{}, 0, fmt.Errorf("query uplink interface rollups: %w", err)
	}
	defer rows.Close()

	type dayAgg struct {
		rxAvg uint64
		rxMax uint64
		txAvg uint64
		txMax uint64
	}
	type targetAgg struct {
		rxSum float64
		txSum float64
		rxMax uint64
		txMax uint64
		days  int
	}
	byDay := make(map[string]*dayAgg)
	dayOrder := make([]string, 0)
	byTarget := make(map[string]*targetAgg, len(targets))
	targetKey := func(devID int64, ifName string) string {
		return fmt.Sprintf("%d:%s", devID, strings.ToLower(strings.TrimSpace(ifName)))
	}

	for rows.Next() {
		var (
			day      string
			devID    int64
			ifName   string
			dayRxAvg uint64
			dayRxMax uint64
			dayTxAvg uint64
			dayTxMax uint64
		)
		if err := rows.Scan(&day, &devID, &ifName, &dayRxAvg, &dayRxMax, &dayTxAvg, &dayTxMax); err != nil {
			return TrafficSummary{}, 0, fmt.Errorf("scan uplink interface rollup: %w", err)
		}
		dAcc := byDay[day]
		if dAcc == nil {
			dAcc = &dayAgg{}
			byDay[day] = dAcc
			dayOrder = append(dayOrder, day)
		}
		dAcc.rxAvg += dayRxAvg
		dAcc.rxMax += dayRxMax
		dAcc.txAvg += dayTxAvg
		dAcc.txMax += dayTxMax

		tk := targetKey(devID, ifName)
		tAcc := byTarget[tk]
		if tAcc == nil {
			tAcc = &targetAgg{}
			byTarget[tk] = tAcc
		}
		tAcc.rxSum += float64(dayRxAvg)
		tAcc.txSum += float64(dayTxAvg)
		tAcc.days++
		if dayRxMax > tAcc.rxMax {
			tAcc.rxMax = dayRxMax
		}
		if dayTxMax > tAcc.txMax {
			tAcc.txMax = dayTxMax
		}
	}
	if err := rows.Err(); err != nil {
		return TrafficSummary{}, 0, fmt.Errorf("iterate uplink interface rollups: %w", err)
	}

	var (
		traffic TrafficSummary
		rxSum   float64
		txSum   float64
	)
	for _, day := range dayOrder {
		dAcc := byDay[day]
		markActiveDay(day)
		acc := ensureBucket(day)
		acc.rxSum += float64(dAcc.rxAvg)
		acc.rxDays++
		acc.txSum += float64(dAcc.txAvg)
		acc.txDays++

		rxSum += float64(dAcc.rxAvg)
		txSum += float64(dAcc.txAvg)
		if dAcc.rxMax > traffic.MaxRxBps {
			traffic.MaxRxBps = dAcc.rxMax
		}
		if dAcc.txMax > traffic.MaxTxBps {
			traffic.MaxTxBps = dAcc.txMax
		}
	}
	days := len(dayOrder)
	if days > 0 {
		traffic.AvgRxBps = uint64(rxSum / float64(days))
		traffic.AvgTxBps = uint64(txSum / float64(days))
	}

	if len(targets) > 1 {
		breakdown := make([]UplinkTrafficItem, 0, len(targets))
		for _, t := range targets {
			item := UplinkTrafficItem{
				DeviceID:      t.deviceID,
				DeviceName:    t.deviceName,
				InterfaceName: t.interfaceName,
			}
			if tAcc := byTarget[targetKey(t.deviceID, t.interfaceName)]; tAcc != nil && tAcc.days > 0 {
				item.AvgRxBps = uint64(tAcc.rxSum / float64(tAcc.days))
				item.MaxRxBps = tAcc.rxMax
				item.AvgTxBps = uint64(tAcc.txSum / float64(tAcc.days))
				item.MaxTxBps = tAcc.txMax
			}
			breakdown = append(breakdown, item)
		}
		traffic.UplinkBreakdown = breakdown
	}

	return traffic, days, nil
}

func (s *MySQLStore) loadDeviceFallbackTraffic(
	ctx context.Context,
	period ResolvedPeriod,
	deviceID int64,
	ensureBucket func(string) *bucketAcc,
	markActiveDay func(string),
) (TrafficSummary, error) {
	query := `
		SELECT DATE_FORMAT(r.day_date, '%Y-%m-%d'),
		       SUM(COALESCE(r.avg_rx_bps, 0)), MAX(COALESCE(r.max_rx_bps, 0)),
		       SUM(COALESCE(r.avg_tx_bps, 0)), MAX(COALESCE(r.max_tx_bps, 0))
		FROM daily_device_rollups r
		INNER JOIN rtrwnet_devices d ON d.id = r.device_id
		WHERE r.day_date >= ? AND r.day_date <= ?`
	args := []any{period.FromDate, period.ToDate}
	if deviceID > 0 {
		query += ` AND r.device_id = ?`
		args = append(args, deviceID)
	} else {
		query += ` AND d.device_type = 'router'`
	}
	query += ` GROUP BY r.day_date ORDER BY r.day_date ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return TrafficSummary{}, fmt.Errorf("query fallback device traffic: %w", err)
	}
	defer rows.Close()

	var (
		traffic TrafficSummary
		rxSum   float64
		txSum   float64
		days    int
	)
	for rows.Next() {
		var (
			day      string
			dayRxAvg float64
			dayRxMax uint64
			dayTxAvg float64
			dayTxMax uint64
		)
		if err := rows.Scan(&day, &dayRxAvg, &dayRxMax, &dayTxAvg, &dayTxMax); err != nil {
			return TrafficSummary{}, fmt.Errorf("scan fallback device traffic: %w", err)
		}
		if dayRxAvg == 0 && dayTxAvg == 0 && dayRxMax == 0 && dayTxMax == 0 {
			continue
		}
		markActiveDay(day)
		acc := ensureBucket(day)
		acc.rxSum += dayRxAvg
		acc.rxDays++
		acc.txSum += dayTxAvg
		acc.txDays++

		rxSum += dayRxAvg
		txSum += dayTxAvg
		days++
		if dayRxMax > traffic.MaxRxBps {
			traffic.MaxRxBps = dayRxMax
		}
		if dayTxMax > traffic.MaxTxBps {
			traffic.MaxTxBps = dayTxMax
		}
	}
	if err := rows.Err(); err != nil {
		return TrafficSummary{}, fmt.Errorf("iterate fallback device traffic: %w", err)
	}
	if days > 0 {
		traffic.AvgRxBps = uint64(rxSum / float64(days))
		traffic.AvgTxBps = uint64(txSum / float64(days))
	}
	return traffic, nil
}

func (s *MySQLStore) loadSubscriberAndONUMetrics(
	ctx context.Context,
	period ResolvedPeriod,
	deviceID int64,
	ensureBucket func(string) *bucketAcc,
) (SubscriberQuality, error) {
	query := `
		SELECT DATE_FORMAT(day_date, '%Y-%m-%d'),
		       SUM(avg_pppoe), SUM(max_pppoe),
		       SUM(avg_hotspot), SUM(max_hotspot),
		       SUM(avg_total), SUM(max_total)
		FROM daily_subscriber_rollups
		WHERE day_date >= ? AND day_date <= ?`
	args := []any{period.FromDate, period.ToDate}
	if deviceID > 0 {
		query += ` AND device_id = ?`
		args = append(args, deviceID)
	}
	query += ` GROUP BY day_date ORDER BY day_date ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return SubscriberQuality{}, fmt.Errorf("query daily subscriber rollups: %w", err)
	}
	defer rows.Close()

	var (
		sub        SubscriberQuality
		days       int
		sumPPPoE   float64
		sumHotspot float64
		sumTotal   float64
	)
	for rows.Next() {
		var (
			day        string
			avgP, avgH float64
			avgT       float64
			maxP, maxH int
			maxT       int
		)
		if err := rows.Scan(&day, &avgP, &maxP, &avgH, &maxH, &avgT, &maxT); err != nil {
			return SubscriberQuality{}, fmt.Errorf("scan daily subscriber rollup: %w", err)
		}
		acc := ensureBucket(day)
		acc.subDays++
		acc.avgPPPoESum += avgP
		if maxP > acc.maxPPPoE {
			acc.maxPPPoE = maxP
		}
		acc.avgHotspotSum += avgH
		if maxH > acc.maxHotspot {
			acc.maxHotspot = maxH
		}

		days++
		sumPPPoE += avgP
		sumHotspot += avgH
		sumTotal += avgT
		if maxP > sub.MaxPPPoE {
			sub.MaxPPPoE = maxP
		}
		if maxH > sub.MaxHotspot {
			sub.MaxHotspot = maxH
		}
		if maxT > sub.MaxTotal {
			sub.MaxTotal = maxT
		}
	}
	if err := rows.Err(); err != nil {
		return SubscriberQuality{}, fmt.Errorf("iterate daily subscriber rollups: %w", err)
	}
	if days > 0 {
		sub.AvgPPPoE = round1(sumPPPoE / float64(days))
		sub.AvgHotspot = round1(sumHotspot / float64(days))
		sub.AvgTotal = round1(sumTotal / float64(days))
	}

	// Current active OLT ONU snapshot (excludes archived decommissioned ONUs)
	onuQuery := `
		SELECT COUNT(*),
		       COALESCE(SUM(CASE WHEN status = 'online' THEN 1 ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN status = 'offline' THEN 1 ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN rx_power_dbm IS NOT NULL AND rx_power_dbm < -27 THEN 1 ELSE 0 END), 0)
		FROM olt_onus
		WHERE archived_at IS NULL`
	var onuArgs []any
	if deviceID > 0 {
		onuQuery += ` AND device_id = ?`
		onuArgs = append(onuArgs, deviceID)
	}
	if err := s.db.QueryRowContext(ctx, onuQuery, onuArgs...).Scan(
		&sub.ONUTotal, &sub.ONUOnline, &sub.ONUOffline, &sub.ONUWeakSignal,
	); err != nil {
		return SubscriberQuality{}, fmt.Errorf("query onu report summary: %w", err)
	}
	if sub.ONUTotal > 0 {
		sub.ONUOnlinePct = round1(float64(sub.ONUOnline) * 100.0 / float64(sub.ONUTotal))
	}

	return sub, nil
}

type stabilitySubjectAcc struct {
	item        UnstableSubject
	dailyCounts map[string]int
}

type stabilityScanResult struct {
	totalIncidents int
	offlineEvents  int
	onlineEvents   int
	offlineByDay   map[string]int
	activeDays     map[string]struct{}
	bySubject      map[string]*stabilitySubjectAcc
}

func (s *MySQLStore) scanStabilityAlerts(
	ctx context.Context,
	period ResolvedPeriod,
	deviceID int64,
) (stabilityScanResult, error) {
	query := `
		SELECT a.device_id, d.name, a.subject_type, a.subject_key, a.subject_name, a.status, a.created_at
		FROM alerts_log a
		INNER JOIN rtrwnet_devices d ON d.id = a.device_id
		WHERE a.subject_type IN ('onu', 'interface')
		  AND a.status IN ('online', 'offline')
		  AND a.created_at >= ? AND a.created_at < ?`
	args := []any{period.StartUTC, period.EndUTC}
	if deviceID > 0 {
		query += ` AND a.device_id = ?`
		args = append(args, deviceID)
	}
	query += ` ORDER BY a.created_at ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return stabilityScanResult{}, fmt.Errorf("query alerts for stability report: %w", err)
	}
	defer rows.Close()

	res := stabilityScanResult{
		offlineByDay: make(map[string]int),
		activeDays:   make(map[string]struct{}),
		bySubject:    make(map[string]*stabilitySubjectAcc),
	}

	for rows.Next() {
		var (
			devID   int64
			devName string
			sType   string
			sKey    string
			sName   string
			status  string
			at      time.Time
		)
		if err := rows.Scan(&devID, &devName, &sType, &sKey, &sName, &status, &at); err != nil {
			return stabilityScanResult{}, fmt.Errorf("scan stability alert: %w", err)
		}
		at = at.UTC()
		res.totalIncidents++
		dayStr := at.In(jakarta).Format("2006-01-02")
		res.activeDays[dayStr] = struct{}{}
		if status == "offline" {
			res.offlineEvents++
			res.offlineByDay[dayStr]++
		} else {
			res.onlineEvents++
		}

		cat := sType
		if sType == "interface" && isPPPoE(sKey, sName) {
			cat = "pppoe"
		}
		mapKey := fmt.Sprintf("%d:%s:%s", devID, cat, sKey)
		entry := res.bySubject[mapKey]
		if entry == nil {
			entry = &stabilitySubjectAcc{
				item: UnstableSubject{
					DeviceID:    devID,
					DeviceName:  devName,
					Category:    cat,
					SubjectKey:  sKey,
					SubjectName: sName,
				},
				dailyCounts: make(map[string]int),
			}
			res.bySubject[mapKey] = entry
		}
		entry.item.Transitions++
		entry.dailyCounts[dayStr]++
		if status == "offline" {
			entry.item.OfflineCount++
		} else {
			entry.item.OnlineCount++
		}
		if at.After(entry.item.LastEventAt) {
			entry.item.LastEventAt = at
		}
	}
	if err := rows.Err(); err != nil {
		return stabilityScanResult{}, fmt.Errorf("iterate stability alerts: %w", err)
	}
	return res, nil
}

func (s *MySQLStore) finalizeStabilityMetrics(
	ctx context.Context,
	deviceID int64,
	raw stabilityScanResult,
	ensureBucket func(string) *bucketAcc,
	activeDaySet map[string]struct{},
	sub SubscriberQuality,
) StabilitySummary {
	for dayStr := range raw.activeDays {
		activeDaySet[dayStr] = struct{}{}
	}
	for dayStr, cnt := range raw.offlineByDay {
		ensureBucket(dayStr).incidents += cnt
	}

	stab := StabilitySummary{
		TotalIncidents: raw.totalIncidents,
		OfflineEvents:  raw.offlineEvents,
		OnlineEvents:   raw.onlineEvents,
	}

	activeDays := max(1, len(activeDaySet))
	minPop := 50
	if deviceID > 0 {
		minPop = 20
	}
	popBase := max(minPop, int(math.Round(sub.AvgPPPoE))+sub.ONUTotal)

	var (
		flappingDaysTotal     int
		intermittentDaysTotal int
		infraFlappingDays     int
		infraIntermittentDays int
	)

	candidates := make([]UnstableSubject, 0)
	for _, entry := range raw.bySubject {
		it := entry.item
		isCoreInfra := it.Category == "interface" && IsReportableInterfaceName(it.SubjectName)
		peakDaily := 0
		for _, dayCnt := range entry.dailyCounts {
			if dayCnt > peakDaily {
				peakDaily = dayCnt
			}
			switch {
			case dayCnt >= 6:
				flappingDaysTotal++
				if isCoreInfra {
					infraFlappingDays++
				}
			case dayCnt >= 3:
				intermittentDaysTotal++
				if isCoreInfra {
					infraIntermittentDays++
				}
			}
		}
		it.PeakDailyTransitions = peakDaily
		if peakDaily < 3 {
			continue
		}
		if peakDaily >= 6 {
			it.Severity = "flapping"
			stab.FlappingSubjects++
		} else {
			it.Severity = "intermittent"
			stab.IntermittentSubjects++
		}
		candidates = append(candidates, it)
	}

	stab.ActiveDays = activeDays
	stab.PopulationBase = popBase
	stab.AvgDailyFlapping = round1(float64(flappingDaysTotal) / float64(activeDays))
	stab.AvgDailyIntermittent = round1(float64(intermittentDaysTotal) / float64(activeDays))
	stab.AvgDailyInfraFlapping = round1(float64(infraFlappingDays) / float64(activeDays))
	stab.AvgDailyInfraIntermittent = round1(float64(infraIntermittentDays) / float64(activeDays))
	stab.TopUnstable = sortTopUnstable(candidates, 10)
	s.enrichUnstableIdentifiers(ctx, stab.TopUnstable)
	return stab
}

// enrichUnstableIdentifiers populates MACAddress for ONU rows (from olt_onus)
// and PPPoE/interface rows (Caller ID MAC from network_interface_latest).
func (s *MySQLStore) enrichUnstableIdentifiers(ctx context.Context, items []UnstableSubject) {
	if len(items) == 0 || s.db == nil {
		return
	}

	var onuClauses []string
	var onuArgs []any
	var ifClauses []string
	var ifArgs []any

	for _, it := range items {
		if it.Category == "onu" {
			onuClauses = append(onuClauses, `(device_id = ? AND onu_key = ?)`)
			onuArgs = append(onuArgs, it.DeviceID, it.SubjectKey)
		} else {
			ifClauses = append(ifClauses, `(device_id = ? AND interface_name = ?)`)
			ifArgs = append(ifArgs, it.DeviceID, it.SubjectKey)
		}
	}

	onuMACs := make(map[string]string)
	if len(onuClauses) > 0 {
		rows, err := s.db.QueryContext(ctx,
			`SELECT device_id, onu_key, COALESCE(mac_address, '')
			 FROM olt_onus
			 WHERE `+strings.Join(onuClauses, ` OR `),
			onuArgs...,
		)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var devID int64
				var key, mac string
				if err := rows.Scan(&devID, &key, &mac); err == nil {
					if m := strings.ToUpper(strings.TrimSpace(mac)); m != "" {
						onuMACs[fmt.Sprintf("%d:%s", devID, key)] = m
					}
				}
			}
		}
	}

	ifMACs := make(map[string]string)
	if len(ifClauses) > 0 {
		rows, err := s.db.QueryContext(ctx,
			`SELECT device_id, interface_name, COALESCE(caller_id, '')
			 FROM network_interface_latest
			 WHERE `+strings.Join(ifClauses, ` OR `),
			ifArgs...,
		)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var devID int64
				var name, callerID string
				if err := rows.Scan(&devID, &name, &callerID); err == nil {
					if m := strings.ToUpper(strings.TrimSpace(callerID)); m != "" {
						ifMACs[fmt.Sprintf("%d:%s", devID, name)] = m
					}
				}
			}
		}
	}

	for i := range items {
		k := fmt.Sprintf("%d:%s", items[i].DeviceID, items[i].SubjectKey)
		if items[i].Category == "onu" {
			items[i].MACAddress = onuMACs[k]
		} else {
			items[i].MACAddress = ifMACs[k]
		}
	}
}

func (s *MySQLStore) loadDeviceDowntimes(
	ctx context.Context,
	period ResolvedPeriod,
	deviceID int64,
) ([]DeviceDowntimeReport, error) {
	query := `
		SELECT d.id, d.name, d.device_type, d.ip_address, d.status, d.last_offline_at,
		       COALESCE(SUM(r.sample_count), 0) AS total_samples,
		       COALESCE(SUM(r.reachable_count), 0) AS reachable_samples,
		       COALESCE(SUM(r.down_count), 0) AS down_count,
		       COALESCE(SUM(r.downtime_seconds), 0) AS downtime_seconds
		FROM rtrwnet_devices d
		LEFT JOIN daily_device_rollups r
		  ON r.device_id = d.id
		 AND r.day_date >= ? AND r.day_date <= ?`
	args := []any{period.FromDate, period.ToDate}
	if deviceID > 0 {
		query += ` WHERE d.id = ?`
		args = append(args, deviceID)
	}
	query += ` GROUP BY d.id, d.name, d.device_type, d.ip_address, d.status, d.last_offline_at
	           ORDER BY downtime_seconds DESC, down_count DESC, d.name ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query per-device downtime rollups: %w", err)
	}
	defer rows.Close()

	out := make([]DeviceDowntimeReport, 0)
	for rows.Next() {
		var (
			item          DeviceDowntimeReport
			lastOfflineAt sql.NullTime
			reachable     int
		)
		if err := rows.Scan(
			&item.DeviceID, &item.DeviceName, &item.DeviceType, &item.IPAddress,
			&item.CurrentStatus, &lastOfflineAt,
			&item.TotalSamples, &reachable, &item.DownCount, &item.DowntimeSeconds,
		); err != nil {
			return nil, fmt.Errorf("scan per-device downtime rollup: %w", err)
		}
		if item.TotalSamples >= reachable {
			item.OfflineSamples = item.TotalSamples - reachable
		}
		if item.TotalSamples > 0 {
			pct := round2(float64(reachable) * 100.0 / float64(item.TotalSamples))
			item.UptimePct = &pct
		}
		if lastOfflineAt.Valid {
			t := lastOfflineAt.Time.UTC()
			item.LastOfflineAt = &t
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate per-device downtime rollups: %w", err)
	}
	return out, nil
}

func (s *MySQLStore) loadTaskSummary(ctx context.Context, period ResolvedPeriod, deviceID int64, now time.Time) (TaskSummary, error) {
	var out TaskSummary
	whereDev := ""
	args := []any{period.StartUTC, period.EndUTC, period.StartUTC, period.EndUTC, now}
	if deviceID > 0 {
		whereDev = ` WHERE device_id = ?`
		args = append(args, deviceID)
	}
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(CASE WHEN created_at >= ? AND created_at < ? THEN 1 ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN status = 'done' AND completed_at >= ? AND completed_at < ? THEN 1 ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN status <> 'done' THEN 1 ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN status <> 'done' AND due_at IS NOT NULL AND due_at < ? THEN 1 ELSE 0 END), 0)
		 FROM noc_tasks`+whereDev,
		args...,
	).Scan(&out.CreatedInPeriod, &out.CompletedInPeriod, &out.ActiveNow, &out.OverdueNow)
	if err != nil {
		return TaskSummary{}, fmt.Errorf("query task report summary: %w", err)
	}
	return out, nil
}

func finalizeSeries(seriesMap map[string]*bucketAcc, groupBy string) []TrendBucket {
	keys := make([]string, 0, len(seriesMap))
	for k := range seriesMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make([]TrendBucket, 0, len(keys))
	for _, k := range keys {
		acc := seriesMap[k]
		item := TrendBucket{
			Bucket:     k,
			Label:      bucketLabel(k, groupBy),
			MaxPPPoE:   acc.maxPPPoE,
			MaxHotspot: acc.maxHotspot,
			Incidents:  acc.incidents,
		}
		if acc.samples > 0 {
			v := round2(float64(acc.reachable) * 100.0 / float64(acc.samples))
			item.UptimePct = &v
		}
		if acc.pingChecks > 0 {
			loss := round2(acc.pingLossSum / float64(acc.pingChecks))
			item.AvgPacketLoss = &loss
			if acc.pingLatWeight > 0 {
				lat := round2(acc.pingLatSum / float64(acc.pingLatWeight))
				item.AvgLatencyMs = &lat
			}
		} else if acc.devLatSamples > 0 {
			lat := round2(acc.devLatSum / float64(acc.devLatSamples))
			item.AvgLatencyMs = &lat
		}
		if acc.subDays > 0 {
			item.AvgPPPoE = round1(acc.avgPPPoESum / float64(acc.subDays))
			item.AvgHotspot = round1(acc.avgHotspotSum / float64(acc.subDays))
		}
		if acc.rxDays > 0 {
			item.AvgRxBps = uint64(acc.rxSum / float64(acc.rxDays))
		}
		if acc.txDays > 0 {
			item.AvgTxBps = uint64(acc.txSum / float64(acc.txDays))
		}
		out = append(out, item)
	}
	return out
}

func isPPPoE(key, name string) bool {
	lk := strings.ToLower(strings.TrimSpace(key))
	ln := strings.ToLower(strings.TrimSpace(name))
	return strings.HasPrefix(lk, "<pppoe-") || strings.HasPrefix(lk, "pppoe-") ||
		strings.HasPrefix(ln, "<pppoe-") || strings.HasPrefix(ln, "pppoe-")
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
