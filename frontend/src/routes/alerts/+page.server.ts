import type { PageServerLoad } from './$types';
import { listAlerts } from '#lib/server/api';
import type { AlertEvent } from '#lib/types';

export const load: PageServerLoad = async () => {
	let alerts: AlertEvent[] = [];
	let apiError: string | null = null;

	try {
		alerts = await listAlerts({ limit: 200 });
	} catch (err) {
		console.error('Gagal memuat notifikasi alert:', err);
		apiError = 'Tidak dapat terhubung ke API monitoring. Pastikan service api berjalan.';
	}

	return {
		alerts,
		apiError
	};
};
