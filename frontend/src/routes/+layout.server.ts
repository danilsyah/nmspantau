import type { LayoutServerLoad } from './$types';
import { getAppName } from '#lib/server/api';

const DEFAULT_APP_NAME = 'Jaringanku';

export const load: LayoutServerLoad = async ({ locals }) => {
	let appName = DEFAULT_APP_NAME;
	try {
		appName = (await getAppName()) || DEFAULT_APP_NAME;
	} catch (err) {
		console.error('Gagal memuat nama aplikasi:', err);
	}

	return {
		user: locals.user ?? null,
		permissions: locals.permissions ?? [],
		appName
	};
};
