import { redirect } from '@sveltejs/kit';
import type { RequestHandler } from './$types';
import { logout } from '#lib/server/api';
import { clearSessionCookie, getSessionToken } from '#lib/server/session';

export const POST: RequestHandler = async ({ cookies }) => {
	const token = getSessionToken(cookies);
	if (token) {
		try {
			await logout(token);
		} catch (err) {
			console.error('Gagal mengakhiri sesi di API:', err);
		}
	}

	clearSessionCookie(cookies);
	redirect(303, '/login');
};
