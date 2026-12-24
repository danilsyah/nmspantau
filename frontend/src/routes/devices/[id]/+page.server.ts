import { error, fail, redirect } from '@sveltejs/kit';
import type { Actions, PageServerLoad } from './$types';
import {
	ApiError,
	archiveOnu,
	deleteDevice,
	getDevice,
	getLatestDeviceMetric,
	listDeviceOnus,
	listDevicePingChecks,
	listDeviceTraffic,
	listInterfaces,
	restoreOnu,
	syncDeviceOnus,
	updateDevice,
	updateOnuAlias
} from '#lib/server/api';
import { actionFailure, deviceInputFromForm, publicFormValues } from '#lib/server/form';
import type { InterfaceInfo, OltOnu, OltOnuSummary, PingCheck, TrafficPoint } from '#lib/types';

function parseID(raw: string): number | null {
	const id = Number(raw);
	return Number.isInteger(id) && id > 0 ? id : null;
}

const ranges = ['1h', '6h', '24h'];
const rangeLabels: Record<string, string> = { '1h': '1 jam', '6h': '6 jam', '24h': '24 jam' };
const emptyOnuSummary: OltOnuSummary = {
	total: 0,
	online: 0,
	offline: 0,
	unknown: 0,
	weakSignal: 0,
	archived: 0
};

export const load: PageServerLoad = async ({ params, url }) => {
	const id = parseID(params.id);
	if (!id) {
		error(404, 'Perangkat tidak ditemukan.');
	}

	const requestedRange = url.searchParams.get('range') ?? '1h';
	const range = ranges.includes(requestedRange) ? requestedRange : '1h';
	const iface = (url.searchParams.get('iface') ?? '').slice(0, 128);

	try {
		const [device, latestMetric, pingChecks, interfaces, traffic] = await Promise.all([
			getDevice(id),
			getLatestDeviceMetric(id).catch(() => null),
			listDevicePingChecks(id).catch(() => [] as PingCheck[]),
			listInterfaces(id).catch(() => [] as InterfaceInfo[]),
			listDeviceTraffic(id, iface, range).catch(() => [] as TrafficPoint[])
		]);

		let onus: OltOnu[] = [];
		let onuSummary: OltOnuSummary = emptyOnuSummary;
		if (device.deviceType === 'olt') {
			const onuResult = await listDeviceOnus(id, { archived: 'all' }).catch(() => ({
				data: [] as OltOnu[],
				summary: emptyOnuSummary
			}));
			onus = onuResult.data;
			onuSummary = onuResult.summary;
		}

		return {
			device,
			latestMetric,
			pingChecks,
			interfaces,
			traffic,
			range,
			rangeLabels,
			iface,
			onus,
			onuSummary
		};
	} catch (err) {
		if (err instanceof ApiError && err.status === 404) {
			error(404, 'Perangkat tidak ditemukan.');
		}

		console.error(`Gagal memuat perangkat ${id}:`, err);
		error(502, 'API tidak dapat dihubungi. Coba lagi beberapa saat lagi.');
	}
};

export const actions: Actions = {
	update: async ({ params, request }) => {
		const id = parseID(params.id);
		if (!id) {
			return actionFailure(404, 'Perangkat tidak ditemukan.');
		}

		const form = await request.formData();
		const input = deviceInputFromForm(form);

		try {
			await updateDevice(id, input);
		} catch (err) {
			if (err instanceof ApiError) {
				const status = err.status >= 400 && err.status < 500 ? err.status : 502;
				return actionFailure(status, err.message, err.fields, publicFormValues(input));
			}

			console.error(`Gagal memperbarui perangkat ${id}:`, err);
			return actionFailure(
				502,
				'API tidak dapat dihubungi. Coba lagi.',
				{},
				publicFormValues(input)
			);
		}

		redirect(303, '/devices?notice=updated');
	},

	delete: async ({ params }) => {
		const id = parseID(params.id);
		if (!id) {
			return actionFailure(404, 'Perangkat tidak ditemukan.');
		}

		try {
			await deleteDevice(id);
		} catch (err) {
			if (err instanceof ApiError) {
				const status = err.status >= 400 && err.status < 500 ? err.status : 502;
				return actionFailure(status, err.message);
			}

			console.error(`Gagal menghapus perangkat ${id}:`, err);
			return actionFailure(502, 'API tidak dapat dihubungi. Coba lagi.');
		}

		redirect(303, '/devices?notice=deleted');
	},

	syncOnus: async ({ params }) => {
		const id = parseID(params.id);
		if (!id) {
			return actionFailure(404, 'Perangkat tidak ditemukan.');
		}

		try {
			const res = await syncDeviceOnus(id);
			return { onuNotice: `Berhasil menyinkronkan ${res.summary.total} ONU dari OLT.` };
		} catch (err) {
			if (err instanceof ApiError) {
				return fail(err.status >= 400 && err.status < 500 ? err.status : 502, {
					onuError: err.message
				});
			}
			console.error(`Gagal menyinkronkan ONU OLT ${id}:`, err);
			return fail(502, { onuError: 'Gagal menghubungi API untuk sinkronisasi ONU.' });
		}
	},

	updateOnuAlias: async ({ params, request }) => {
		const id = parseID(params.id);
		if (!id) {
			return fail(404, { onuError: 'Perangkat tidak ditemukan.' });
		}

		const form = await request.formData();
		const onuId = Number(form.get('onuId'));
		const aliasValue = form.get('alias');
		const alias = typeof aliasValue === 'string' ? aliasValue : '';

		if (!Number.isInteger(onuId) || onuId < 1) {
			return fail(400, { onuError: 'ID ONU tidak valid.' });
		}

		try {
			await updateOnuAlias(id, onuId, alias);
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

	archiveOnu: async ({ params, request }) => {
		const id = parseID(params.id);
		if (!id) {
			return fail(404, { onuError: 'Perangkat tidak ditemukan.' });
		}
		const form = await request.formData();
		const onuId = Number(form.get('onuId'));
		if (!Number.isInteger(onuId) || onuId < 1) {
			return fail(400, { onuError: 'ID ONU tidak valid.' });
		}

		try {
			const archived = await archiveOnu(id, onuId);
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

	restoreOnu: async ({ params, request }) => {
		const id = parseID(params.id);
		if (!id) {
			return fail(404, { onuError: 'Perangkat tidak ditemukan.' });
		}
		const form = await request.formData();
		const onuId = Number(form.get('onuId'));
		if (!Number.isInteger(onuId) || onuId < 1) {
			return fail(400, { onuError: 'ID ONU tidak valid.' });
		}

		try {
			const restored = await restoreOnu(id, onuId);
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
