import { fail, redirect } from '@sveltejs/kit';
import type { Actions, PageServerLoad } from './$types';
import { ApiError, login } from '#lib/server/api';
import { setSessionCookie } from '#lib/server/session';

function text(form: FormData, key: string): string {
	const value = form.get(key);
	return typeof value === 'string' ? value.trim() : '';
}

function safeRedirect(value: string | null): string {
	if (
		!value ||
		!value.startsWith('/') ||
		value.startsWith('//') ||
		value.includes('\\') ||
		/\s/.test(value)
	) {
		return '/';
	}
	return value;
}

export const load: PageServerLoad = ({ url }) => {
	return {
		redirectTo: safeRedirect(url.searchParams.get('redirectTo'))
	};
};

export const actions: Actions = {
	default: async ({ request, cookies, url }) => {
		const form = await request.formData();
		const email = text(form, 'email');
		const password = text(form, 'password');
		const redirectTo = safeRedirect(text(form, 'redirectTo'));

		if (!email || !password) {
			return fail(422, {
				error: 'Email dan kata sandi wajib diisi.',
				email,
				redirectTo
			});
		}

		try {
			const result = await login(email, password);
			setSessionCookie(cookies, result.token, result.expiresAt, url.protocol === 'https:');
		} catch (err) {
			if (err instanceof ApiError) {
				const status = err.status >= 400 && err.status < 500 ? err.status : 502;
				return fail(status, {
					error: err.message || 'Email atau kata sandi salah.',
					email,
					redirectTo
				});
			}

			console.error('Gagal masuk ke dashboard:', err);
			return fail(502, {
				error: 'API tidak dapat dihubungi. Coba lagi.',
				email,
				redirectTo
			});
		}

		redirect(303, redirectTo);
	}
};
