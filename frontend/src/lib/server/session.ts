import type { Cookies } from '@sveltejs/kit';

export const SESSION_COOKIE = 'jaringanku_session';

export function getSessionToken(cookies: Cookies): string {
	return cookies.get(SESSION_COOKIE) ?? '';
}

export function setSessionCookie(
	cookies: Cookies,
	token: string,
	expiresAt: string,
	secure: boolean
): void {
	const expires = new Date(expiresAt);
	const maxAge = Number.isNaN(expires.getTime())
		? 60 * 60 * 24 * 7
		: Math.max(60, Math.floor((expires.getTime() - Date.now()) / 1000));

	cookies.set(SESSION_COOKIE, token, {
		path: '/',
		httpOnly: true,
		sameSite: 'lax',
		secure,
		maxAge
	});
}

export function clearSessionCookie(cookies: Cookies): void {
	cookies.delete(SESSION_COOKIE, { path: '/' });
}
