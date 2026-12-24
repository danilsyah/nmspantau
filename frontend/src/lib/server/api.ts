import { API_BASE_URL } from '$app/env/private';
import { AsyncLocalStorage } from 'node:async_hooks';
import type {
	AlertEvent,
	AlertSource,
	AlertStatus,
	AnomalyCategory,
	AnomalyReport,
	AnomalySeverity,
	AnomalyWindow,
	AuthUser,
	BrandingSettings,
	BrandingSettingsInput,
	ConnectionTestResult,
	ConnectionType,
	Device,
	DeviceFilters,
	DeviceInput,
	DeviceMetric,
	InterfaceInfo,
	OltOnu,
	OltOnuSummary,
	OltOnuWithDevice,
	OnuMaintenanceSettings,
	PingDeviceTargetHealth,
	PingCheck,
	PermissionItem,
	PingTargetHealth,
	Role,
	RoleInput,
	SessionInfo,
	SnmpVersion,
	SubscriberAlertSettings,
	SubscriberAlertSettingsInput,
	SubscriberRange,
	SubscriberService,
	SubscriberSnapshot,
	SubscriberSummary,
	TelegramSettings,
	TelegramSettingsInput,
	TrafficPoint,
	UserInput,
	WhatsAppSettings,
	WhatsAppSettingsInput,
	LoginResult,
	NOCReport,
	NocTask,
	NocTaskAssignee,
	NocTaskInput,
	NocTaskStatus,
	NocTaskSummary,
	ReportMode
} from '#lib/types';

const baseUrl = () => API_BASE_URL.replace(/\/+$/, '');

// The server hooks wrap every authenticated request in this async context so
// existing API helpers keep their signatures while sending the session token.
const authContext = new AsyncLocalStorage<{ token: string }>();

export function runWithAuth<T>(token: string | undefined, callback: () => T): T {
	return authContext.run({ token: token ?? '' }, callback);
}

function activeToken(): string {
	return authContext.getStore()?.token ?? '';
}

export class ApiError extends Error {
	readonly status: number;
	readonly fields: Record<string, string>;

	constructor(status: number, message: string, fields: Record<string, string> = {}) {
		super(message);
		this.name = 'ApiError';
		this.status = status;
		this.fields = fields;
	}
}

interface ErrorPayload {
	error?: {
		code?: string;
		message?: string;
		fields?: Record<string, string>;
	};
}

async function request<T>(path: string, init?: RequestInit, tokenOverride?: string): Promise<T> {
	const token = tokenOverride ?? activeToken();
	const headers: Record<string, string> = {
		accept: 'application/json',
		...(init?.body ? { 'content-type': 'application/json' } : {})
	};
	if (token) {
		headers.authorization = `Bearer ${token}`;
	}

	const response = await fetch(`${baseUrl()}${path}`, {
		...init,
		headers
	});

	if (response.status === 204) {
		return undefined as T;
	}

	const payload: unknown = await response.json().catch(() => null);

	if (!response.ok) {
		const apiError = (payload as ErrorPayload | null)?.error;
		throw new ApiError(
			response.status,
			apiError?.message ?? 'Permintaan ke API gagal.',
			apiError?.fields ?? {}
		);
	}

	return payload as T;
}

export async function listDevices(filters: DeviceFilters = {}): Promise<Device[]> {
	const params = new URLSearchParams();
	if (filters.search) {
		params.set('search', filters.search);
	}
	if (filters.status) {
		params.set('status', filters.status);
	}

	const query = params.toString();
	const payload = await request<{ data: Device[] }>(`/api/v1/devices${query ? `?${query}` : ''}`);
	return payload.data;
}

export async function getDevice(id: number): Promise<Device> {
	const payload = await request<{ data: Device }>(`/api/v1/devices/${id}`);
	return payload.data;
}

export async function createDevice(input: DeviceInput): Promise<Device> {
	const payload = await request<{ data: Device }>('/api/v1/devices', {
		method: 'POST',
		body: JSON.stringify(input)
	});
	return payload.data;
}

export async function updateDevice(id: number, input: DeviceInput): Promise<Device> {
	const payload = await request<{ data: Device }>(`/api/v1/devices/${id}`, {
		method: 'PUT',
		body: JSON.stringify(input)
	});
	return payload.data;
}

export async function updateDeviceUplink(
	id: number,
	payload:
		| string
		| {
				uplinkInterface?: string;
				uplinkInterfaces?: string[];
				add?: string;
				remove?: string;
		  }
): Promise<Device> {
	const body = typeof payload === 'string' ? { uplinkInterface: payload } : payload;
	const res = await request<{ data: Device }>(`/api/v1/devices/${id}/uplink`, {
		method: 'PATCH',
		body: JSON.stringify(body)
	});
	return res.data;
}

export async function deleteDevice(id: number): Promise<void> {
	await request<void>(`/api/v1/devices/${id}`, { method: 'DELETE' });
}

export async function testDeviceConnection(
	id: number,
	input: ConnectionTestInput = {}
): Promise<ConnectionTestResult> {
	const payload = await request<{ data: ConnectionTestResult }>(
		`/api/v1/devices/${id}/test-connection`,
		{
			method: 'POST',
			body: JSON.stringify(input)
		}
	);
	return payload.data;
}

export async function listLatestMetrics(): Promise<DeviceMetric[]> {
	const payload = await request<{ data: DeviceMetric[] }>('/api/v1/metrics/latest');
	return payload.data;
}

export async function getLatestDeviceMetric(id: number): Promise<DeviceMetric | null> {
	const payload = await request<{ data: DeviceMetric | null }>(
		`/api/v1/devices/${id}/metrics/latest`
	);
	return payload.data;
}

export async function listDeviceMetrics(
	id: number,
	range = '1h',
	limit = 120
): Promise<DeviceMetric[]> {
	const params = new URLSearchParams({ range, limit: String(limit) });
	const payload = await request<{ data: DeviceMetric[] }>(
		`/api/v1/devices/${id}/metrics?${params.toString()}`
	);
	return payload.data;
}

export async function listTraffic(range = '1h', limit = 120): Promise<TrafficPoint[]> {
	const params = new URLSearchParams({ range, limit: String(limit) });
	const payload = await request<{ data: TrafficPoint[] }>(
		`/api/v1/metrics/traffic?${params.toString()}`
	);
	return payload.data;
}

export async function listInterfaces(
	deviceId?: number,
	options?: { reportable?: boolean }
): Promise<InterfaceInfo[]> {
	const base = deviceId ? `/api/v1/devices/${deviceId}/interfaces` : '/api/v1/interfaces';
	const path = options?.reportable ? `${base}?reportable=1` : base;
	const payload = await request<{ data: InterfaceInfo[] }>(path);
	return payload.data;
}

export async function listDeviceTraffic(
	id: number,
	iface = '',
	range = '1h',
	limit = 120
): Promise<TrafficPoint[]> {
	const params = new URLSearchParams({ range, limit: String(limit) });
	if (iface) {
		params.set('interface', iface);
	}
	const payload = await request<{ data: TrafficPoint[] }>(
		`/api/v1/devices/${id}/traffic?${params.toString()}`
	);
	return payload.data;
}

export interface AlertFilters {
	limit?: number;
	deviceId?: number;
	source?: AlertSource;
	status?: AlertStatus;
}

export async function listAlerts(filters: AlertFilters = {}): Promise<AlertEvent[]> {
	const params = new URLSearchParams();
	if (filters.limit) params.set('limit', String(filters.limit));
	if (filters.deviceId) params.set('deviceId', String(filters.deviceId));
	if (filters.source) params.set('source', filters.source);
	if (filters.status) params.set('status', filters.status);
	const query = params.toString();
	const payload = await request<{ data: AlertEvent[] }>(
		`/api/v1/alerts${query ? `?${query}` : ''}`
	);
	return payload.data;
}

export async function getWhatsAppSettings(): Promise<WhatsAppSettings> {
	const payload = await request<{ data: WhatsAppSettings }>('/api/v1/settings/whatsapp');
	return payload.data;
}

export async function saveWhatsAppSettings(
	input: WhatsAppSettingsInput
): Promise<WhatsAppSettings> {
	const payload = await request<{ data: WhatsAppSettings }>('/api/v1/settings/whatsapp', {
		method: 'PUT',
		body: JSON.stringify(input)
	});
	return payload.data;
}

export async function testWhatsAppGateway(): Promise<void> {
	await request<{ data: { sent: boolean } }>('/api/v1/settings/whatsapp/test', {
		method: 'POST'
	});
}

export async function getTelegramSettings(): Promise<TelegramSettings> {
	const payload = await request<{ data: TelegramSettings }>('/api/v1/settings/telegram');
	return payload.data;
}

export async function saveTelegramSettings(
	input: TelegramSettingsInput
): Promise<TelegramSettings> {
	const payload = await request<{ data: TelegramSettings }>('/api/v1/settings/telegram', {
		method: 'PUT',
		body: JSON.stringify(input)
	});
	return payload.data;
}

export async function testTelegramGateway(): Promise<void> {
	await request<{ data: { sent: boolean } }>('/api/v1/settings/telegram/test', {
		method: 'POST'
	});
}

const APP_NAME_CACHE_TTL_MS = 30_000;
let appNameCache: { value: string; expiresAt: number } | null = null;

export async function getAppName(): Promise<string> {
	const now = Date.now();
	if (appNameCache && now < appNameCache.expiresAt) {
		return appNameCache.value;
	}
	const payload = await request<{ data: { appName: string } }>('/api/v1/settings/app-name');
	appNameCache = {
		value: payload.data.appName,
		expiresAt: now + APP_NAME_CACHE_TTL_MS
	};
	return payload.data.appName;
}

export async function getBrandingSettings(): Promise<BrandingSettings> {
	const payload = await request<{ data: BrandingSettings }>('/api/v1/settings/branding');
	return payload.data;
}

export async function saveBrandingSettings(
	input: BrandingSettingsInput
): Promise<BrandingSettings> {
	const payload = await request<{ data: BrandingSettings }>('/api/v1/settings/branding', {
		method: 'PUT',
		body: JSON.stringify(input)
	});
	appNameCache = {
		value: payload.data.appName,
		expiresAt: Date.now() + APP_NAME_CACHE_TTL_MS
	};
	return payload.data;
}

export async function getOnuMaintenanceSettings(): Promise<OnuMaintenanceSettings> {
	const payload = await request<{ data: OnuMaintenanceSettings }>(
		'/api/v1/settings/onu-maintenance'
	);
	return payload.data;
}

export async function saveOnuMaintenanceSettings(
	autoArchiveDays: number
): Promise<OnuMaintenanceSettings> {
	const payload = await request<{ data: OnuMaintenanceSettings }>(
		'/api/v1/settings/onu-maintenance',
		{
			method: 'PUT',
			body: JSON.stringify({ autoArchiveDays })
		}
	);
	return payload.data;
}

export async function listPingHealth(): Promise<PingTargetHealth[]> {
	const payload = await request<{ data: PingTargetHealth[] }>('/api/v1/ping/health');
	return payload.data;
}

export async function listDevicePingHealth(): Promise<PingDeviceTargetHealth[]> {
	const payload = await request<{ data: PingDeviceTargetHealth[] }>('/api/v1/ping/health/devices');
	return payload.data;
}

export async function listPingChecks(): Promise<PingCheck[]> {
	const payload = await request<{ data: PingCheck[] }>('/api/v1/ping/checks');
	return payload.data;
}

export async function listDevicePingChecks(
	id: number,
	range = '1h',
	limit = 120
): Promise<PingCheck[]> {
	const params = new URLSearchParams({ range, limit: String(limit) });
	const payload = await request<{ data: PingCheck[] }>(
		`/api/v1/devices/${id}/ping?${params.toString()}`
	);
	return payload.data;
}

export async function listAllOnus(filters?: {
	deviceId?: number;
	status?: string;
	ponPort?: string;
	search?: string;
	archived?: 'active' | 'only' | 'all';
}): Promise<{ data: OltOnuWithDevice[]; summary: OltOnuSummary }> {
	const params = new URLSearchParams();
	if (filters?.deviceId) params.set('deviceId', String(filters.deviceId));
	if (filters?.status) params.set('status', filters.status);
	if (filters?.ponPort) params.set('ponPort', filters.ponPort);
	if (filters?.search) params.set('search', filters.search);
	if (filters?.archived) params.set('archived', filters.archived);
	const query = params.toString();
	return request<{ data: OltOnuWithDevice[]; summary: OltOnuSummary }>(
		`/api/v1/onus${query ? `?${query}` : ''}`
	);
}

export async function listDeviceOnus(
	deviceId: number,
	options?: { archived?: 'active' | 'only' | 'all' }
): Promise<{ data: OltOnu[]; summary: OltOnuSummary }> {
	const suffix = options?.archived ? `?archived=${encodeURIComponent(options.archived)}` : '';
	return request<{ data: OltOnu[]; summary: OltOnuSummary }>(
		`/api/v1/devices/${deviceId}/onus${suffix}`
	);
}

export async function archiveOnu(deviceId: number, onuId: number): Promise<OltOnu> {
	const payload = await request<{ data: OltOnu }>(
		`/api/v1/devices/${deviceId}/onus/${onuId}/archive`,
		{ method: 'POST' }
	);
	return payload.data;
}

export async function restoreOnu(deviceId: number, onuId: number): Promise<OltOnu> {
	const payload = await request<{ data: OltOnu }>(
		`/api/v1/devices/${deviceId}/onus/${onuId}/restore`,
		{ method: 'POST' }
	);
	return payload.data;
}

export async function syncDeviceOnus(
	deviceId: number
): Promise<{ data: OltOnu[]; summary: OltOnuSummary }> {
	return request<{ data: OltOnu[]; summary: OltOnuSummary }>(
		`/api/v1/devices/${deviceId}/onus/sync`,
		{ method: 'POST' }
	);
}

export async function updateOnuAlias(
	deviceId: number,
	onuId: number,
	alias: string
): Promise<OltOnu> {
	const payload = await request<{ data: OltOnu }>(`/api/v1/devices/${deviceId}/onus/${onuId}`, {
		method: 'PATCH',
		body: JSON.stringify({ alias })
	});
	return payload.data;
}

export async function listAnomalies(filters?: {
	window?: AnomalyWindow;
	category?: AnomalyCategory;
	severity?: AnomalySeverity;
	deviceId?: number;
	minTransitions?: number;
}): Promise<AnomalyReport> {
	const params = new URLSearchParams();
	if (filters?.window) params.set('window', filters.window);
	if (filters?.category) params.set('category', filters.category);
	if (filters?.severity) params.set('severity', filters.severity);
	if (filters?.deviceId) params.set('deviceId', String(filters.deviceId));
	if (filters?.minTransitions) params.set('minTransitions', String(filters.minTransitions));
	const query = params.toString();
	const payload = await request<{ data: AnomalyReport }>(
		`/api/v1/anomalies${query ? `?${query}` : ''}`
	);
	return payload.data;
}

export async function listSubscribers(filters?: {
	range?: SubscriberRange;
	service?: SubscriberService;
	deviceId?: number;
}): Promise<SubscriberSnapshot> {
	const params = new URLSearchParams();
	if (filters?.range) params.set('range', filters.range);
	if (filters?.service) params.set('service', filters.service);
	if (filters?.deviceId) params.set('deviceId', String(filters.deviceId));
	const query = params.toString();
	const payload = await request<{ data: SubscriberSnapshot }>(
		`/api/v1/subscribers${query ? `?${query}` : ''}`
	);
	return payload.data;
}

export async function getSubscribersSummary(): Promise<SubscriberSummary> {
	const payload = await request<{ data: SubscriberSummary }>('/api/v1/subscribers/summary');
	return payload.data;
}

export async function getSubscriberAlertSettings(): Promise<SubscriberAlertSettings> {
	const payload = await request<{ data: SubscriberAlertSettings }>(
		'/api/v1/settings/subscriber-alerts'
	);
	return payload.data;
}

export async function saveSubscriberAlertSettings(
	input: SubscriberAlertSettingsInput
): Promise<SubscriberAlertSettings> {
	const payload = await request<{ data: SubscriberAlertSettings }>(
		'/api/v1/settings/subscriber-alerts',
		{
			method: 'PUT',
			body: JSON.stringify(input)
		}
	);
	return payload.data;
}

export interface ConnectionTestInput {
	connectionType?: ConnectionType;
	ipAddress?: string;
	snmpCommunity?: string;
	snmpVersion?: SnmpVersion;
	snmpPort?: number;
	mikrotikUsername?: string;
	mikrotikPassword?: string;
	mikrotikPort?: number;
	mikrotikUseTls?: boolean;
}

export async function login(email: string, password: string): Promise<LoginResult> {
	const payload = await request<{ data: LoginResult }>('/api/v1/auth/login', {
		method: 'POST',
		body: JSON.stringify({ email, password })
	});
	return payload.data;
}

const SESSION_CACHE_TTL_MS = 10_000;
const MAX_SESSION_CACHE_ENTRIES = 500;
const sessionCache = new Map<string, { value: SessionInfo; expiresAt: number }>();

function clearSessionCache(): void {
	sessionCache.clear();
}

export async function getSession(token: string): Promise<SessionInfo> {
	const now = Date.now();
	const cached = sessionCache.get(token);
	if (cached && now < cached.expiresAt) {
		return cached.value;
	}
	if (cached) {
		sessionCache.delete(token);
	}

	const payload = await request<{ data: SessionInfo }>('/api/v1/auth/me', undefined, token);
	if (sessionCache.size >= MAX_SESSION_CACHE_ENTRIES) {
		const oldestKey = sessionCache.keys().next().value;
		if (oldestKey !== undefined) {
			sessionCache.delete(oldestKey);
		}
	}
	sessionCache.set(token, {
		value: payload.data,
		expiresAt: now + SESSION_CACHE_TTL_MS
	});
	return payload.data;
}

export async function logout(token: string): Promise<void> {
	sessionCache.delete(token);
	await request<void>('/api/v1/auth/logout', { method: 'POST' }, token);
}

export async function listUsers(): Promise<AuthUser[]> {
	const payload = await request<{ data: AuthUser[] }>('/api/v1/users');
	return payload.data;
}

export async function createUser(input: UserInput): Promise<AuthUser> {
	const payload = await request<{ data: AuthUser }>('/api/v1/users', {
		method: 'POST',
		body: JSON.stringify(input)
	});
	return payload.data;
}

export async function updateUser(id: number, input: UserInput): Promise<AuthUser> {
	const payload = await request<{ data: AuthUser }>(`/api/v1/users/${id}`, {
		method: 'PUT',
		body: JSON.stringify(input)
	});
	clearSessionCache();
	return payload.data;
}

export async function deleteUser(id: number): Promise<void> {
	await request<void>(`/api/v1/users/${id}`, { method: 'DELETE' });
	clearSessionCache();
}

export async function listRoles(): Promise<Role[]> {
	const payload = await request<{ data: Role[] }>('/api/v1/roles');
	return payload.data;
}

export async function listPermissions(): Promise<PermissionItem[]> {
	const payload = await request<{ data: PermissionItem[] }>('/api/v1/permissions');
	return payload.data;
}

export async function createRole(input: RoleInput): Promise<Role> {
	const payload = await request<{ data: Role }>('/api/v1/roles', {
		method: 'POST',
		body: JSON.stringify(input)
	});
	return payload.data;
}

export async function updateRole(id: number, input: RoleInput): Promise<Role> {
	const payload = await request<{ data: Role }>(`/api/v1/roles/${id}`, {
		method: 'PUT',
		body: JSON.stringify(input)
	});
	clearSessionCache();
	return payload.data;
}

export async function deleteRole(id: number): Promise<void> {
	await request<void>(`/api/v1/roles/${id}`, { method: 'DELETE' });
	clearSessionCache();
}

export interface NOCReportQuery {
	mode?: ReportMode;
	from?: string;
	to?: string;
	year?: number;
	month?: number;
	deviceId?: number;
	interfaceName?: string;
}

function buildReportSearchParams(query: NOCReportQuery): string {
	const params = new URLSearchParams();
	if (query.mode) params.set('mode', query.mode);
	if (query.from) params.set('from', query.from);
	if (query.to) params.set('to', query.to);
	if (query.year) params.set('year', String(query.year));
	if (query.month) params.set('month', String(query.month));
	if (query.deviceId && query.deviceId > 0) params.set('deviceId', String(query.deviceId));
	if (query.deviceId && query.deviceId > 0 && query.interfaceName) {
		params.set('interfaceName', query.interfaceName);
	}
	const str = params.toString();
	return str ? `?${str}` : '';
}

export async function getNOCReport(query: NOCReportQuery = {}): Promise<NOCReport> {
	const payload = await request<{ data: NOCReport }>(
		`/api/v1/reports/noc${buildReportSearchParams(query)}`
	);
	return payload.data;
}

export async function fetchNOCReportCSV(query: NOCReportQuery = {}): Promise<Response> {
	const token = activeToken();
	const headers: Record<string, string> = { accept: 'text/csv' };
	if (token) headers.authorization = `Bearer ${token}`;
	return fetch(`${baseUrl()}/api/v1/reports/noc/csv${buildReportSearchParams(query)}`, {
		headers
	});
}

export async function sendNOCReportSummary(
	query: NOCReportQuery = {}
): Promise<{ sentWa: boolean; sentTelegram: boolean; waError?: string; tgError?: string }> {
	const payload = await request<{
		data: { sentWa: boolean; sentTelegram: boolean; waError?: string; tgError?: string };
	}>(`/api/v1/reports/noc/send${buildReportSearchParams(query)}`, { method: 'POST' });
	return payload.data;
}

export async function listNOCTasks(): Promise<{
	tasks: NocTask[];
	summary: NocTaskSummary;
	assignees: NocTaskAssignee[];
}> {
	const payload = await request<{
		data: { tasks: NocTask[]; summary: NocTaskSummary; assignees: NocTaskAssignee[] };
	}>('/api/v1/tasks');
	return payload.data;
}

export async function getNOCTaskSummary(): Promise<NocTaskSummary> {
	const payload = await request<{ data: NocTaskSummary }>('/api/v1/tasks/summary');
	return payload.data;
}

export async function createNOCTask(input: NocTaskInput): Promise<NocTask> {
	const payload = await request<{ data: NocTask }>('/api/v1/tasks', {
		method: 'POST',
		body: JSON.stringify(input)
	});
	return payload.data;
}

export async function updateNOCTask(id: number, input: NocTaskInput): Promise<NocTask> {
	const payload = await request<{ data: NocTask }>(`/api/v1/tasks/${id}`, {
		method: 'PUT',
		body: JSON.stringify(input)
	});
	return payload.data;
}

export async function moveNOCTask(
	id: number,
	input: { status: NocTaskStatus; position?: number; resolutionNote?: string }
): Promise<NocTask> {
	const payload = await request<{ data: NocTask }>(`/api/v1/tasks/${id}/move`, {
		method: 'PATCH',
		body: JSON.stringify(input)
	});
	return payload.data;
}

export async function deleteNOCTask(id: number): Promise<void> {
	await request<void>(`/api/v1/tasks/${id}`, { method: 'DELETE' });
}
