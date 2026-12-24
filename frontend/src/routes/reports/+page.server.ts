import { fail } from '@sveltejs/kit';
import type { Actions, PageServerLoad } from './$types';
import {
	ApiError,
	getNOCReport,
	listDevices,
	listInterfaces,
	sendNOCReportSummary,
	updateDeviceUplink,
	type NOCReportQuery
} from '#lib/server/api';
import type { Device, InterfaceInfo, NOCReport, ReportMode } from '#lib/types';

const VALID_MODES: ReportMode[] = ['range', 'monthly', 'yearly'];

const EXCLUDED_IFACE_PREFIXES = [
	'<pppoe-',
	'pppoe-',
	'ovpn',
	'l2tp',
	'pptp',
	'sstp',
	'wg',
	'wireguard',
	'eoip',
	'gre',
	'ipip',
	'lo',
	'loopback',
	'bond',
	'vrrp',
	'docker',
	'veth'
];

const ALLOWED_IFACE_PREFIXES = [
	'ether',
	'sfp',
	'qsfp',
	'combo',
	'ge',
	'xge',
	'gpon',
	'epon',
	'pon',
	'eth',
	'wlan',
	'wifi',
	'gigabit',
	'fastethernet',
	'tengig',
	'port',
	'vlan',
	'bridge'
];

function isReportableInterface(name: string): boolean {
	const s = name.trim().toLowerCase();
	if (!s || s.includes('vpn')) return false;
	if (EXCLUDED_IFACE_PREFIXES.some((p) => s.startsWith(p))) return false;
	return ALLOWED_IFACE_PREFIXES.some((p) => s.startsWith(p));
}

const naturalCollator = new Intl.Collator('id', { numeric: true, sensitivity: 'base' });

function parseQuery(params: URLSearchParams): NOCReportQuery {
	const rawMode = params.get('mode') ?? 'monthly';
	const mode: ReportMode = VALID_MODES.includes(rawMode as ReportMode)
		? (rawMode as ReportMode)
		: 'monthly';

	const now = new Date();
	const wibDate = new Date(now.getTime() + 7 * 3600_000);
	const defaultYear = wibDate.getUTCFullYear();
	const defaultMonth = wibDate.getUTCMonth() + 1;
	const defaultTo = wibDate.toISOString().slice(0, 10);
	const defaultFromDate = new Date(wibDate.getTime() - 6 * 86400_000).toISOString().slice(0, 10);

	const query: NOCReportQuery = { mode };
	if (mode === 'range') {
		query.from = params.get('from') || defaultFromDate;
		query.to = params.get('to') || defaultTo;
	} else if (mode === 'monthly') {
		query.year = Number(params.get('year')) || defaultYear;
		query.month = Number(params.get('month')) || defaultMonth;
	} else {
		query.year = Number(params.get('year')) || defaultYear;
	}

	const rawDevice = params.get('deviceId') ?? '0';
	if (/^\d+$/.test(rawDevice) && Number(rawDevice) > 0) {
		query.deviceId = Number(rawDevice);
		const rawIface = (params.get('interfaceName') ?? '').trim();
		if (rawIface) {
			query.interfaceName = rawIface;
		}
	}
	return query;
}

export const load: PageServerLoad = async ({ url }) => {
	const query = parseQuery(url.searchParams);
	let report: NOCReport | null = null;
	let devices: Device[] = [];
	const interfacesByDevice: Record<string, string[]> = {};
	let apiError: string | null = null;

	try {
		const [rep, devRows, ifaceRows] = await Promise.all([
			getNOCReport(query),
			listDevices().catch(() => [] as Device[]),
			listInterfaces(undefined, { reportable: true }).catch(() => [] as InterfaceInfo[])
		]);
		report = rep;
		devices = devRows;

		const sets = new Map<number, Set<string>>();
		for (const item of ifaceRows) {
			if (!isReportableInterface(item.name)) continue;
			let set = sets.get(item.deviceId);
			if (!set) {
				set = new Set<string>();
				sets.set(item.deviceId, set);
			}
			set.add(item.name);
		}
		if (rep.deviceId > 0 && rep.availableInterfaces?.length) {
			let set = sets.get(rep.deviceId);
			if (!set) {
				set = new Set<string>();
				sets.set(rep.deviceId, set);
			}
			for (const name of rep.availableInterfaces) {
				set.add(name);
			}
		}
		for (const [devId, set] of sets.entries()) {
			interfacesByDevice[String(devId)] = Array.from(set).sort((a, b) =>
				naturalCollator.compare(a, b)
			);
		}
	} catch (err) {
		console.error('Gagal memuat laporan NOC:', err);
		apiError =
			err instanceof ApiError
				? err.message
				: 'Tidak dapat memuat laporan NOC. Pastikan service api berjalan.';
	}

	return {
		query,
		report,
		devices,
		interfacesByDevice,
		apiError
	};
};

function str(form: FormData, key: string): string {
	const v = form.get(key);
	return typeof v === 'string' ? v.trim() : '';
}

export const actions: Actions = {
	sendSummary: async ({ request }) => {
		const form = await request.formData();
		const rawMode = str(form, 'mode');
		const mode: ReportMode = VALID_MODES.includes(rawMode as ReportMode)
			? (rawMode as ReportMode)
			: 'monthly';
		const deviceId = Number(str(form, 'deviceId')) || undefined;
		const interfaceName = deviceId ? str(form, 'interfaceName') || undefined : undefined;
		const query: NOCReportQuery = {
			mode,
			from: str(form, 'from') || undefined,
			to: str(form, 'to') || undefined,
			year: Number(str(form, 'year')) || undefined,
			month: Number(str(form, 'month')) || undefined,
			deviceId,
			interfaceName
		};

		try {
			const res = await sendNOCReportSummary(query);
			const channels: string[] = [];
			if (res.sentWa) channels.push('WhatsApp');
			if (res.sentTelegram) channels.push('Telegram');
			return {
				notice: `Ringkasan laporan NOC berhasil dikirim ke ${channels.join(' & ')}.`
			};
		} catch (err) {
			if (err instanceof ApiError) {
				return fail(err.status >= 400 && err.status < 500 ? err.status : 502, {
					error: err.message
				});
			}
			return fail(502, { error: 'Gagal mengirim ringkasan laporan ke kanal notifikasi.' });
		}
	},

	setUplink: async ({ request }) => {
		const form = await request.formData();
		const deviceId = Number(str(form, 'deviceId'));
		const interfaceName = str(form, 'interfaceName');
		const actionMode = str(form, 'uplinkAction') || 'add';
		if (!Number.isFinite(deviceId) || deviceId < 1 || !interfaceName) {
			return fail(400, { error: 'Pilih perangkat dan interface terlebih dahulu.' });
		}

		try {
			const updated = await updateDeviceUplink(
				deviceId,
				actionMode === 'remove' ? { remove: interfaceName } : { add: interfaceName }
			);
			const activeList = updated.uplinkInterfaces?.length
				? updated.uplinkInterfaces.join(' + ')
				: 'otomatis';
			return {
				notice:
					actionMode === 'remove'
						? `Interface ${interfaceName} dihapus dari uplink ${updated.name} (aktif: ${activeList}).`
						: `Interface ${interfaceName} ditambahkan ke uplink ${updated.name} (aktif: ${activeList}).`
			};
		} catch (err) {
			if (err instanceof ApiError) {
				return fail(err.status >= 400 && err.status < 500 ? err.status : 502, {
					error: err.message
				});
			}
			return fail(502, { error: 'Gagal menyimpan interface uplink perangkat.' });
		}
	}
};
