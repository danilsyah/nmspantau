import type { PageServerLoad } from './$types';
import { listSubscribers } from '#lib/server/api';
import type { SubscriberRange, SubscriberSnapshot } from '#lib/types';

const VALID_RANGES: SubscriberRange[] = ['1h', '6h', '24h'];

export const load: PageServerLoad = async ({ url }) => {
	const rawRange = url.searchParams.get('range') ?? '1h';
	const range: SubscriberRange = VALID_RANGES.includes(rawRange as SubscriberRange)
		? (rawRange as SubscriberRange)
		: '1h';
	const rawDevice = url.searchParams.get('deviceId') ?? '0';
	const deviceId = /^\d+$/.test(rawDevice) ? Number(rawDevice) : 0;

	let snapshot: SubscriberSnapshot | null = null;
	let apiError: string | null = null;

	try {
		snapshot = await listSubscribers({
			range,
			deviceId: deviceId > 0 ? deviceId : undefined
		});
	} catch (err) {
		console.error('Gagal memuat data pelanggan aktif:', err);
		apiError = 'Tidak dapat terhubung ke API monitoring. Pastikan service api berjalan.';
	}

	return {
		range,
		deviceId,
		snapshot,
		apiError
	};
};
