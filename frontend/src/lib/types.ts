export type DeviceType = 'router' | 'switch' | 'olt' | 'onu';
export type DeviceStatus = 'online' | 'offline' | 'unknown';
export type SnmpVersion = 'v2c' | 'v3';
export type ConnectionType = 'snmp' | 'api' | 'http';

export interface Device {
	id: number;
	name: string;
	deviceType: DeviceType;
	connectionType: ConnectionType;
	ipAddress: string;
	snmpCommunity: string;
	snmpVersion: SnmpVersion;
	snmpPort: number;
	mikrotikUsername: string;
	mikrotikPort: number;
	mikrotikUseTls: boolean;
	hasMikrotikPassword: boolean;
	uplinkInterface?: string;
	uplinkInterfaces?: string[];
	status: DeviceStatus;
	lastSeenAt: string | null;
	uptimeSeconds?: number | null;
	downtimeSeconds?: number | null;
	lastDowntimeSeconds?: number | null;
	statusChangedAt?: string | null;
	lastOfflineAt?: string | null;
	createdAt: string;
	updatedAt: string;
}

export interface DeviceInput {
	name: string;
	deviceType: DeviceType;
	connectionType: ConnectionType;
	ipAddress: string;
	snmpCommunity: string;
	snmpVersion: SnmpVersion;
	snmpPort: number;
	mikrotikUsername: string;
	mikrotikPassword: string;
	mikrotikPort: number;
	mikrotikUseTls: boolean;
	uplinkInterface?: string;
	uplinkInterfaces?: string[];
}

export interface DeviceFilters {
	search?: string;
	status?: DeviceStatus;
}

export interface DeviceMetric {
	id: number;
	deviceId: number;
	recordedAt: string;
	reachable: boolean;
	latencyMs: number | null;
	cpuUsage: number | null;
	memUsage: number | null;
	ifInOctets: number | null;
	ifOutOctets: number | null;
	rxBps: number | null;
	txBps: number | null;
	packetLoss: number | null;
	createdAt: string;
}

export interface TrafficPoint {
	recordedAt: string;
	rxBps: number;
	txBps: number;
}

export interface InterfaceInfo {
	deviceId: number;
	deviceName: string;
	name: string;
	latestRxBps: number | null;
	latestTxBps: number | null;
}

export type PingStatus = 'ok' | 'degraded' | 'down' | 'unknown';

export interface PingTargetHealth {
	targetKey: string;
	targetName: string;
	targetHost: string;
	status: PingStatus;
	devicesChecked: number;
	devicesReachable: number;
	packetLoss: number;
	avgLatencyMs: number | null;
	checkedAt: string | null;
}

export interface PingDeviceTargetHealth extends PingTargetHealth {
	deviceId: number;
	deviceName: string;
}

export interface PingCheck {
	id: number;
	deviceId: number;
	deviceName: string;
	targetKey: string;
	targetName: string;
	targetHost: string;
	recordedAt: string;
	sent: number;
	received: number;
	reachable: boolean;
	packetLoss: number;
	avgLatencyMs: number | null;
	maxLatencyMs: number | null;
	message: string;
	createdAt: string;
}

export const PING_STATUS_LABELS: Record<PingStatus, string> = {
	ok: 'Baik',
	degraded: 'Degradasi',
	down: 'Gagal',
	unknown: 'Belum ada data'
};

export function pingStatusLabel(value: PingStatus): string {
	return PING_STATUS_LABELS[value] ?? value;
}

export type AlertSource = 'device' | 'onu' | 'interface' | 'anomaly' | 'subscriber';
export type AlertStatus = 'online' | 'offline' | 'anomaly';

export interface AlertEvent {
	id: number;
	deviceId: number;
	deviceName: string;
	source: AlertSource;
	subjectKey: string;
	subjectName: string;
	status: AlertStatus;
	message: string;
	sentToWa: boolean;
	sentAt: string | null;
	error?: string;
	sentToTelegram: boolean;
	telegramSentAt: string | null;
	telegramError?: string;
	createdAt: string;
}

export const ALERT_SOURCE_LABELS: Record<AlertSource, string> = {
	device: 'Perangkat',
	onu: 'ONU',
	interface: 'Interface',
	anomaly: 'Anomali',
	subscriber: 'Pelanggan Aktif'
};

export const ALERT_STATUS_LABELS: Record<AlertStatus, string> = {
	online: 'Online',
	offline: 'Offline',
	anomaly: 'Anomali'
};

export function alertSourceLabel(value: AlertSource): string {
	return ALERT_SOURCE_LABELS[value] ?? value;
}

export function alertStatusLabel(value: AlertStatus): string {
	return ALERT_STATUS_LABELS[value] ?? value;
}

export interface WhatsAppSettings {
	hasToken: boolean;
	tokenHint: string;
	groupId: string;
	active: boolean;
	enabled: boolean;
	updatedAt: string | null;
}

export interface WhatsAppSettingsInput {
	enabled: boolean;
	token: string;
	groupId: string;
}

export interface TelegramSettings {
	hasToken: boolean;
	tokenHint: string;
	chatId: string;
	active: boolean;
	enabled: boolean;
	updatedAt: string | null;
}

export interface TelegramSettingsInput {
	enabled: boolean;
	botToken: string;
	chatId: string;
}

export interface BrandingSettings {
	appName: string;
	brandName: string;
	updatedAt: string | null;
}

export interface BrandingSettingsInput {
	appName?: string;
	brandName?: string;
}

export interface OnuMaintenanceSettings {
	autoArchiveDays: number;
	archivedNow?: number;
	updatedAt: string | null;
}

export interface OltOnu {
	id: number;
	deviceId: number;
	onuKey: string;
	ponPort: string;
	onuNumber: number;
	macAddress: string;
	oltName: string;
	alias: string;
	displayName: string;
	status: DeviceStatus;
	txPowerDbm: number | null;
	rxPowerDbm: number | null;
	distanceM: number | null;
	temperatureC: number | null;
	uptimeSeconds: number | null;
	downtimeSeconds: number | null;
	lastDowntimeSeconds: number | null;
	statusChangedAt: string | null;
	lastOnlineAt: string | null;
	lastOfflineAt: string | null;
	lastPolledAt: string | null;
	archivedAt: string | null;
	archiveReason: string;
	createdAt: string;
	updatedAt: string;
}

export interface OltOnuWithDevice extends OltOnu {
	deviceName: string;
	deviceIp: string;
}

export interface OltOnuSummary {
	total: number;
	online: number;
	offline: number;
	unknown: number;
	weakSignal: number;
	archived: number;
}

/** Grade kualitas redaman optik Rx berdasarkan daya (dBm). */
export type RxGrade = 'A' | 'B' | 'C';

export const RX_GRADE_THRESHOLDS = {
	/** Di bawah nilai ini masuk grade C (kritis). */
	criticalBelow: -30,
	/** Di bawah nilai ini masuk grade B (lemah); di atasnya grade A (baik). */
	weakBelow: -27
} as const;

export const RX_GRADE_LABELS: Record<RxGrade, string> = {
	A: 'Baik',
	B: 'Lemah',
	C: 'Kritis'
};

export function rxGrade(value: number | null | undefined): RxGrade | null {
	if (value === null || value === undefined || Number.isNaN(value)) {
		return null;
	}
	if (value < RX_GRADE_THRESHOLDS.criticalBelow) {
		return 'C';
	}
	if (value < RX_GRADE_THRESHOLDS.weakBelow) {
		return 'B';
	}
	return 'A';
}

export function rxGradeLabel(grade: RxGrade | null | undefined): string {
	return grade ? RX_GRADE_LABELS[grade] : 'Tanpa data';
}

export interface ConnectionTestResult {
	protocol?: ConnectionType;
	reachable: boolean;
	latencyMs: number;
	message: string;
	sysDescr?: string;
	sysName?: string;
	sysUptime?: string;
	identity?: string;
	version?: string;
	boardName?: string;
	uptime?: string;
	cpuLoad?: number;
}

export const DEVICE_TYPE_OPTIONS: ReadonlyArray<{ value: DeviceType; label: string }> = [
	{ value: 'router', label: 'Router' },
	{ value: 'switch', label: 'Switch' },
	{ value: 'olt', label: 'OLT' },
	{ value: 'onu', label: 'ONU' }
];

export const DEVICE_TYPE_LABELS: Record<DeviceType, string> = {
	router: 'Router',
	switch: 'Switch',
	olt: 'OLT',
	onu: 'ONU'
};

export const DEVICE_STATUS_LABELS: Record<DeviceStatus, string> = {
	online: 'Online',
	offline: 'Offline',
	unknown: 'Belum terpantau'
};

export const CONNECTION_TYPE_OPTIONS: ReadonlyArray<{ value: ConnectionType; label: string }> = [
	{ value: 'snmp', label: 'SNMP' },
	{ value: 'api', label: 'MikroTik API' },
	{ value: 'http', label: 'MikroTik HTTP (REST)' }
];

export const CONNECTION_TYPE_LABELS: Record<ConnectionType, string> = {
	snmp: 'SNMP',
	api: 'MikroTik API',
	http: 'MikroTik HTTP'
};

export function typeLabel(value: DeviceType): string {
	return DEVICE_TYPE_LABELS[value] ?? value;
}

export function statusLabel(value: DeviceStatus): string {
	return DEVICE_STATUS_LABELS[value] ?? value;
}

export function connectionLabel(value: ConnectionType): string {
	return CONNECTION_TYPE_LABELS[value] ?? value;
}

export function connectionSummary(
	device: Pick<
		Device,
		'connectionType' | 'snmpVersion' | 'snmpPort' | 'mikrotikPort' | 'mikrotikUseTls'
	>
): string {
	switch (device.connectionType) {
		case 'api':
			return `${device.mikrotikUseTls ? 'API-SSL' : 'API'} · :${device.mikrotikPort}`;
		case 'http':
			return `${device.mikrotikUseTls ? 'HTTPS' : 'HTTP'} · :${device.mikrotikPort}`;
		default:
			return `SNMP ${device.snmpVersion} · :${device.snmpPort}`;
	}
}

export type AnomalyCategory = 'pppoe' | 'onu' | 'interface';
export type AnomalySeverity = 'flapping' | 'intermittent';
export type AnomalyWindow = '1h' | '6h' | '24h' | '7d';

export interface AnomalyTransition {
	status: 'online' | 'offline';
	at: string;
}

export interface AnomalyItem {
	category: AnomalyCategory;
	severity: AnomalySeverity;
	deviceId: number;
	deviceName: string;
	subjectKey: string;
	subjectName: string;
	identifier?: string;
	ponPort?: string;
	currentStatus: string;
	rxPowerDbm?: number | null;
	txPowerDbm?: number | null;
	transitions: number;
	offlineCount: number;
	onlineCount: number;
	flapsPerHour: number;
	avgCycleSeconds?: number | null;
	reason: string;
	firstEventAt: string;
	lastEventAt: string;
	recentTransitions: AnomalyTransition[];
}

export interface AnomalySummary {
	total: number;
	flapping: number;
	intermittent: number;
	pppoe: number;
	onu: number;
	interface: number;
	totalTransitions: number;
}

export interface AnomalyReport {
	window: AnomalyWindow;
	generatedAt: string;
	summary: AnomalySummary;
	items: AnomalyItem[];
}

export const ANOMALY_CATEGORY_LABELS: Record<AnomalyCategory, string> = {
	pppoe: 'PPPoE',
	onu: 'ONU',
	interface: 'Interface'
};

export const ANOMALY_SEVERITY_LABELS: Record<AnomalySeverity, string> = {
	flapping: 'Flapping',
	intermittent: 'Intermittent'
};

export function anomalyCategoryLabel(value: AnomalyCategory): string {
	return ANOMALY_CATEGORY_LABELS[value] ?? value;
}

export function anomalySeverityLabel(value: AnomalySeverity): string {
	return ANOMALY_SEVERITY_LABELS[value] ?? value;
}

export interface AuthUser {
	id: number;
	name: string;
	email: string;
	roleId: number | null;
	roleName: string;
	roleSlug: string;
	waNumber: string;
	isActive: boolean;
	lastLoginAt: string | null;
	createdAt: string;
	updatedAt: string;
}

export interface PermissionItem {
	code: string;
	name: string;
	group: string;
	description: string;
}

export interface Role {
	id: number;
	name: string;
	slug: string;
	description: string;
	isSystem: boolean;
	permissions: string[];
	userCount: number;
	createdAt: string;
	updatedAt: string;
}

export interface RoleInput {
	name: string;
	description: string;
	permissions: string[];
}

export interface UserInput {
	name: string;
	email: string;
	password: string;
	roleId: number;
	waNumber: string;
	isActive: boolean;
}

export interface LoginResult {
	token: string;
	expiresAt: string;
	user: AuthUser;
	permissions: string[];
}

export interface SessionInfo {
	user: AuthUser;
	permissions: string[];
}

export type SubscriberService = 'pppoe' | 'hotspot';
export type SubscriberRange = '1h' | '6h' | '24h';

export interface SubscriberSession {
	deviceId: number;
	deviceName: string;
	serviceType: SubscriberService;
	sessionKey: string;
	username: string;
	ipAddress: string;
	callerId: string;
	uptimeSeconds: number;
	startedAt: string;
	rxBps: number | null;
	txBps: number | null;
	recordedAt: string;
}

export interface SubscriberRouterStatus {
	deviceId: number;
	deviceName: string;
	deviceStatus: DeviceStatus;
	reachable: boolean;
	lastSyncedAt: string | null;
	stale: boolean;
	pppoeCount: number;
	hotspotCount: number;
	totalCount: number;
}

export interface SubscriberTrendPoint {
	recordedAt: string;
	pppoeCount: number;
	hotspotCount: number;
	totalCount: number;
}

export interface SubscriberSummary {
	total: number;
	pppoe: number;
	hotspot: number;
	routerCount: number;
	unreachableRouters: number;
}

export interface SubscriberSnapshot {
	summary: SubscriberSummary;
	routers: SubscriberRouterStatus[];
	sessions: SubscriberSession[];
	trend: SubscriberTrendPoint[];
	range: SubscriberRange;
	generatedAt: string;
}

export interface SubscriberAlertSettings {
	enabled: boolean;
	dropPercent: number;
	minSessions: number;
	updatedAt: string | null;
}

export interface SubscriberAlertSettingsInput {
	enabled: boolean;
	dropPercent: number;
	minSessions: number;
}

export type ReportMode = 'range' | 'monthly' | 'yearly';
export type ReportChartMetric = 'incidents' | 'subscribers' | 'latency' | 'traffic';

export interface ReportPeriod {
	mode: ReportMode;
	label: string;
	fromDate: string;
	toDate: string;
	groupBy: 'day' | 'month';
	daysCount: number;
}

export interface ReportHealth {
	score: number;
	grade: 'A' | 'B' | 'C' | 'D';
	label: string;
	breakdown: {
		availability: number;
		internet: number;
		stability: number;
		optical: number;
	};
}

export interface ReportPingTarget {
	targetKey: string;
	targetName: string;
	targetHost: string;
	checkCount: number;
	uptimePct: number;
	avgLatencyMs: number | null;
	maxLatencyMs: number | null;
	avgPacketLoss: number | null;
}

export interface ReportInternetQuality {
	deviceUptimePct: number | null;
	avgLatencyMs: number | null;
	maxLatencyMs: number | null;
	avgPacketLoss: number | null;
	totalSamples: number;
	totalPingChecks: number;
	pingSources?: string[];
	pingTargets: ReportPingTarget[];
}

export interface ReportSubscriberQuality {
	avgPppoe: number;
	maxPppoe: number;
	avgHotspot: number;
	maxHotspot: number;
	avgTotal: number;
	maxTotal: number;
	onuTotal: number;
	onuOnline: number;
	onuOffline: number;
	onuWeakSignal: number;
	onuOnlinePct: number;
}

export interface ReportUnstableSubject {
	deviceId: number;
	deviceName: string;
	category: 'pppoe' | 'onu' | 'interface';
	subjectKey: string;
	subjectName: string;
	macAddress?: string;
	transitions: number;
	peakDailyTransitions?: number;
	offlineCount: number;
	onlineCount: number;
	severity: 'flapping' | 'intermittent';
	lastEventAt: string;
}

export interface ReportStability {
	totalIncidents: number;
	offlineEvents: number;
	onlineEvents: number;
	flappingSubjects: number;
	intermittentSubjects: number;
	activeDays?: number;
	avgDailyFlapping?: number;
	avgDailyIntermittent?: number;
	avgDailyInfraFlapping?: number;
	avgDailyInfraIntermittent?: number;
	populationBase?: number;
	topUnstable: ReportUnstableSubject[];
}

export interface ReportUplinkTrafficItem {
	deviceId: number;
	deviceName: string;
	interfaceName: string;
	avgRxBps: number;
	maxRxBps: number;
	avgTxBps: number;
	maxTxBps: number;
}

export interface ReportTraffic {
	avgRxBps: number;
	maxRxBps: number;
	avgTxBps: number;
	maxTxBps: number;
	sourceLabel?: string;
	sourceMode?: 'interface' | 'uplink_configured' | 'uplink_auto' | 'device_fallback';
	configuredUplink?: string;
	configuredUplinks?: string[];
	uplinkBreakdown?: ReportUplinkTrafficItem[];
}

export interface ReportTaskSummary {
	createdInPeriod: number;
	completedInPeriod: number;
	activeNow: number;
	overdueNow: number;
}

export interface ReportDeviceDowntime {
	deviceId: number;
	deviceName: string;
	deviceType: DeviceType;
	ipAddress: string;
	currentStatus: DeviceStatus;
	totalSamples: number;
	offlineSamples: number;
	uptimePct: number | null;
	downCount: number;
	downtimeSeconds: number;
	lastOfflineAt?: string | null;
}

export interface ReportTrendBucket {
	bucket: string;
	label: string;
	uptimePct: number | null;
	avgLatencyMs: number | null;
	avgPacketLoss: number | null;
	avgPppoe: number;
	maxPppoe: number;
	avgHotspot: number;
	maxHotspot: number;
	incidents: number;
	avgRxBps: number;
	avgTxBps: number;
}

export interface NOCReport {
	period: ReportPeriod;
	deviceId: number;
	deviceName: string;
	interfaceName?: string;
	availableInterfaces?: string[];
	health: ReportHealth;
	internet: ReportInternetQuality;
	subscribers: ReportSubscriberQuality;
	stability: ReportStability;
	traffic: ReportTraffic;
	tasks: ReportTaskSummary;
	deviceDowntimes?: ReportDeviceDowntime[];
	series: ReportTrendBucket[];
	generatedAt: string;
}

export type NocTaskStatus = 'backlog' | 'todo' | 'in_progress' | 'done';
export type NocTaskPriority = 'low' | 'medium' | 'high' | 'critical';
export type NocTaskCategory = 'outage' | 'optical' | 'maintenance' | 'installation' | 'other';

export interface NocTask {
	id: number;
	title: string;
	description: string;
	status: NocTaskStatus;
	priority: NocTaskPriority;
	category: NocTaskCategory;
	deviceId: number | null;
	deviceName: string;
	subjectName: string;
	assigneeId: number | null;
	assigneeName: string;
	createdBy: number | null;
	creatorName: string;
	dueAt: string | null;
	overdue: boolean;
	resolutionNote: string;
	completedAt: string | null;
	position: number;
	createdAt: string;
	updatedAt: string;
}

export interface NocTaskAssignee {
	id: number;
	name: string;
	roleName: string;
}

export interface NocTaskPrefill {
	title: string;
	description: string;
	category: NocTaskCategory;
	priority: NocTaskPriority;
	deviceId: number | null;
	subjectName: string;
}

export interface NocTaskSummary {
	total: number;
	backlog: number;
	todo: number;
	inProgress: number;
	done: number;
	active: number;
	overdue: number;
}

export interface NocTaskInput {
	title: string;
	description?: string;
	status: NocTaskStatus;
	priority: NocTaskPriority;
	category: NocTaskCategory;
	deviceId?: number | null;
	subjectName?: string;
	assigneeId?: number | null;
	dueAt?: string | null;
	resolutionNote?: string;
}

export const TASK_STATUS_LABELS: Record<NocTaskStatus, string> = {
	backlog: 'Backlog',
	todo: 'Todo',
	in_progress: 'In Progress',
	done: 'Done'
};

export const TASK_PRIORITY_LABELS: Record<NocTaskPriority, string> = {
	low: 'Rendah',
	medium: 'Sedang',
	high: 'Tinggi',
	critical: 'Kritis'
};

export const TASK_CATEGORY_LABELS: Record<NocTaskCategory, string> = {
	outage: 'Gangguan',
	optical: 'Redaman',
	maintenance: 'Perawatan',
	installation: 'Instalasi',
	other: 'Lainnya'
};
