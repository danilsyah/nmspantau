import { redirect } from '@sveltejs/kit';
import type { Actions, PageServerLoad } from './$types';
import { ApiError, deleteDevice, listDevices, listLatestMetrics } from '#lib/server/api';
import { actionFailure } from '#lib/server/form';
import type { Device, DeviceMetric } from '#lib/types';

const notices: Record<string, string> = {
	created: 'Perangkat berhasil ditambahkan.',
	updated: 'Perubahan perangkat berhasil disimpan.',
	deleted: 'Perangkat berhasil dihapus.'
};

export const load: PageServerLoad = async ({ url }) => {
	let devices: Device[] = [];
	let latestMetrics: Record<number, DeviceMetric> = {};
	let apiError: string | null = null;

	try {
		const [deviceRows, metricRows] = await Promise.all([
			listDevices(),
			listLatestMetrics().catch(() => [] as DeviceMetric[])
		]);
		devices = deviceRows;
		latestMetrics = Object.fromEntries(metricRows.map((metric) => [metric.deviceId, metric]));
	} catch (err) {
		console.error('Gagal memuat daftar perangkat:', err);
		apiError = 'Tidak dapat terhubung ke API monitoring. Pastikan service api berjalan.';
	}

	const noticeKey = url.searchParams.get('notice') ?? '';

	return {
		devices,
		latestMetrics,
		apiError,
		notice: notices[noticeKey] ?? null
	};
};

export const actions: Actions = {
	delete: async ({ request }) => {
		const form = await request.formData();
		const id = Number(form.get('id'));

		if (!Number.isInteger(id) || id < 1) {
			return actionFailure(400, 'ID perangkat tidak valid.');
		}

		try {
			await deleteDevice(id);
		} catch (err) {
			if (err instanceof ApiError) {
				const status = err.status >= 400 && err.status < 500 ? err.status : 502;
				return actionFailure(status, err.message);
			}

			console.error('Gagal menghapus perangkat:', err);
			return actionFailure(502, 'API tidak dapat dihubungi. Coba lagi.');
		}

		redirect(303, '/devices?notice=deleted');
	}
};
