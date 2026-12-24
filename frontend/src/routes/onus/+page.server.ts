import { fail } from '@sveltejs/kit';
import type { Actions, PageServerLoad } from './$types';
import {
	ApiError,
	archiveOnu,
	listAllOnus,
	listDevices,
	restoreOnu,
	syncDeviceOnus,
	updateOnuAlias
} from '#lib/server/api';
import type { Device, OltOnuSummary, OltOnuWithDevice } from '#lib/types';

const emptySummary: OltOnuSummary = {
	total: 0,
	online: 0,
	offline: 0,
	unknown: 0,
	weakSignal: 0,
	archived: 0
};

export const load: PageServerLoad = async ({ url }) => {
	const rawDeviceId = url.searchParams.get('deviceId') ?? '';
	const parsedDeviceId = Number(rawDeviceId);
	const selectedDeviceId =
		Number.isInteger(parsedDeviceId) && parsedDeviceId > 0 ? parsedDeviceId : 0;

	let olts: Device[] = [];
	let onus: OltOnuWithDevice[] = [];
	let summary: OltOnuSummary = emptySummary;
	let apiError: string | null = null;

	try {
		const [devices, onuRes] = await Promise.all([
			listDevices(),
			listAllOnus({
				deviceId: selectedDeviceId > 0 ? selectedDeviceId : undefined,
				archived: 'all'
			})
		]);
		olts = devices.filter((dev) => dev.deviceType === 'olt');
		onus = onuRes.data;
		summary = onuRes.summary;
	} catch (err) {
		console.error('Gagal memuat daftar ONU OLT:', err);
		apiError = 'Tidak dapat terhubung ke API monitoring. Pastikan service api berjalan.';
	}

	return {
		olts,
		selectedDeviceId,
		onus,
		summary,
		apiError
	};
};

export const actions: Actions = {
	syncOnus: async ({ request }) => {
		const form = await request.formData();
		const deviceId = Number(form.get('deviceId'));
		if (!Number.isInteger(deviceId) || deviceId < 1) {
			return fail(400, { onuError: 'Pilih perangkat OLT terlebih dahulu untuk sinkronisasi.' });
		}

		try {
			const res = await syncDeviceOnus(deviceId);
			return { onuNotice: `Berhasil menyinkronkan ${res.summary.total} ONU dari OLT.` };
		} catch (err) {
			if (err instanceof ApiError) {
				return fail(err.status >= 400 && err.status < 500 ? err.status : 502, {
					onuError: err.message
				});
			}
			console.error(`Gagal menyinkronkan ONU OLT ${deviceId}:`, err);
			return fail(502, { onuError: 'Gagal menghubungi API untuk sinkronisasi ONU.' });
		}
	},

	updateOnuAlias: async ({ request }) => {
		const form = await request.formData();
		const deviceId = Number(form.get('deviceId'));
		const onuId = Number(form.get('onuId'));
		const aliasValue = form.get('alias');
		const alias = typeof aliasValue === 'string' ? aliasValue : '';

		if (!Number.isInteger(deviceId) || deviceId < 1 || !Number.isInteger(onuId) || onuId < 1) {
			return fail(400, { onuError: 'ID perangkat atau ONU tidak valid.' });
		}

		try {
			await updateOnuAlias(deviceId, onuId, alias);
			return { onuNotice: 'Nama alias ONU berhasil disimpan.' };
		} catch (err) {
			if (err instanceof ApiError) {
				return fail(err.status >= 400 && err.status < 500 ? err.status : 502, {
					onuError: err.message
				});
			}
			console.error(`Gagal menyimpan alias ONU ${onuId}:`, err);
			return fail(502, { onuError: 'Gagal menyimpan nama alias ONU.' });
		}
	},

	archiveOnu: async ({ request }) => {
		const form = await request.formData();
		const deviceId = Number(form.get('deviceId'));
		const onuId = Number(form.get('onuId'));

		if (!Number.isInteger(deviceId) || deviceId < 1 || !Number.isInteger(onuId) || onuId < 1) {
			return fail(400, { onuError: 'ID perangkat atau ONU tidak valid.' });
		}

		try {
			const archived = await archiveOnu(deviceId, onuId);
			return {
				onuNotice: `ONU "${archived.displayName}" berhasil diarsipkan dan dikeluarkan dari total aktif & Laporan NOC.`
			};
		} catch (err) {
			if (err instanceof ApiError) {
				return fail(err.status >= 400 && err.status < 500 ? err.status : 502, {
					onuError: err.message
				});
			}
			console.error(`Gagal mengarsipkan ONU ${onuId}:`, err);
			return fail(502, { onuError: 'Gagal mengarsipkan ONU.' });
		}
	},

	restoreOnu: async ({ request }) => {
		const form = await request.formData();
		const deviceId = Number(form.get('deviceId'));
		const onuId = Number(form.get('onuId'));

		if (!Number.isInteger(deviceId) || deviceId < 1 || !Number.isInteger(onuId) || onuId < 1) {
			return fail(400, { onuError: 'ID perangkat atau ONU tidak valid.' });
		}

		try {
			const restored = await restoreOnu(deviceId, onuId);
			return {
				onuNotice: `ONU "${restored.displayName}" berhasil dipulihkan ke pemantauan aktif.`
			};
		} catch (err) {
			if (err instanceof ApiError) {
				return fail(err.status >= 400 && err.status < 500 ? err.status : 502, {
					onuError: err.message
				});
			}
			console.error(`Gagal memulihkan ONU ${onuId}:`, err);
			return fail(502, { onuError: 'Gagal memulihkan ONU.' });
		}
	}
};
