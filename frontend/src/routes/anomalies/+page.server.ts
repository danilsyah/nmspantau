import { ApiError, listAnomalies } from '#lib/server/api';
import type { AnomalyReport, AnomalyWindow } from '#lib/types';
import type { PageServerLoad } from './$types';

const VALID_WINDOWS = new Set<AnomalyWindow>(['1h', '6h', '24h', '7d']);

const EMPTY_REPORT = (window: AnomalyWindow): AnomalyReport => ({
	window,
	generatedAt: new Date().toISOString(),
	summary: {
		total: 0,
		flapping: 0,
		intermittent: 0,
		unstable: 0,
		pppoe: 0,
		onu: 0,
		interface: 0,
		totalTransitions: 0
	},
	items: []
});

export const load: PageServerLoad = async ({ url }) => {
	const rawWindow = url.searchParams.get('window') ?? '24h';
	const window: AnomalyWindow = VALID_WINDOWS.has(rawWindow as AnomalyWindow)
		? (rawWindow as AnomalyWindow)
		: '24h';

	try {
		const report = await listAnomalies({ window });
		return {
			window,
			report,
			apiError: null
		};
	} catch (err) {
		const message =
			err instanceof ApiError
				? err.message
				: 'API monitoring belum dapat dijangkau untuk analisis anomali.';
		return {
			window,
			report: EMPTY_REPORT(window),
			apiError: message
		};
	}
};
