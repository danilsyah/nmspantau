import { fail } from '@sveltejs/kit';
import type { Actions, PageServerLoad } from './$types';
import {
	ApiError,
	getNOCReport,
	listDevices,
	sendNOCReportSummary,
	type NOCReportQuery
} from '#lib/server/api';
import type { Device, NOCReport, ReportMode } from '#lib/types';

const VALID_MODES: ReportMode[] = ['range', 'monthly', 'yearly'];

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
	}
	return query;
}

export const load: PageServerLoad = async ({ url }) => {
	const query = parseQuery(url.searchParams);
	let report: NOCReport | null = null;
	let devices: Device[] = [];
	let apiError: string | null = null;

	try {
		const [rep, devRows] = await Promise.all([
			getNOCReport(query),
			listDevices().catch(() => [] as Device[])
		]);
		report = rep;
		devices = devRows;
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
		const query: NOCReportQuery = {
			mode,
			from: str(form, 'from') || undefined,
			to: str(form, 'to') || undefined,
			year: Number(str(form, 'year')) || undefined,
			month: Number(str(form, 'month')) || undefined,
			deviceId: Number(str(form, 'deviceId')) || undefined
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
	}
};
