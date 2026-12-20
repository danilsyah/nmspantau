import { json, redirect } from '@sveltejs/kit';
import type { Handle } from '@sveltejs/kit/hooks';
import { getSession, runWithAuth } from '#lib/server/api';
import { clearSessionCookie, getSessionToken } from '#lib/server/session';
import type { SessionInfo } from '#lib/types';

const ROUTE_PERMISSIONS: Array<{ match: (pathname: string) => boolean; permission: string }> = [
	{ match: (pathname) => pathname === '/', permission: 'dashboard.view' },
	{ match: (pathname) => pathname === '/devices/new', permission: 'devices.manage' },
	{
		match: (pathname) => pathname === '/devices' || pathname.startsWith('/devices/'),
		permission: 'devices.view'
	},
	{
		match: (pathname) => pathname === '/onus' || pathname.startsWith('/onus/'),
		permission: 'onus.view'
	},
	{
		match: (pathname) => pathname === '/subscribers' || pathname.startsWith('/subscribers/'),
		permission: 'subscribers.view'
	},
	{
		match: (pathname) => pathname === '/anomalies' || pathname.startsWith('/anomalies/'),
		permission: 'anomalies.view'
	},
	{
		match: (pathname) => pathname === '/alerts' || pathname.startsWith('/alerts/'),
		permission: 'alerts.view'
	},
	{
		match: (pathname) => pathname === '/reports' || pathname.startsWith('/reports/'),
		permission: 'reports.view'
	},
	{
		match: (pathname) => pathname === '/tasks' || pathname.startsWith('/tasks/'),
		permission: 'tasks.view'
	},
	{
		match: (pathname) => pathname === '/settings/users' || pathname.startsWith('/settings/users/'),
		permission: 'users.view'
	},
	{
		match: (pathname) => pathname === '/settings/roles' || pathname.startsWith('/settings/roles/'),
		permission: 'roles.view'
	},
	{
		match: (pathname) => pathname === '/settings' || pathname.startsWith('/settings/'),
		permission: 'settings.view'
	}
];

function loginRedirect(pathname: string, search: string): string {
	const target = `${pathname}${search}`;
	return `/login?redirectTo=${encodeURIComponent(target)}`;
}

function routePermission(pathname: string): string | null {
	return ROUTE_PERMISSIONS.find((rule) => rule.match(pathname))?.permission ?? null;
}

export const handle: Handle = async ({ event, resolve }) => {
	const { pathname, search } = event.url;
	const token = getSessionToken(event.cookies);

	if (pathname === '/login') {
		if (token) {
			let valid = false;
			try {
				await getSession(token);
				valid = true;
			} catch {
				clearSessionCookie(event.cookies);
			}
			if (valid) {
				redirect(303, '/');
			}
		}
		return resolve(event);
	}

	if (pathname === '/logout') {
		return resolve(event);
	}

	if (!token) {
		if (pathname.startsWith('/api/')) {
			return json(
				{ error: { message: 'Sesi tidak ditemukan. Silakan masuk terlebih dahulu.' } },
				{ status: 401 }
			);
		}
		redirect(303, loginRedirect(pathname, search));
	}

	let session: SessionInfo;
	try {
		session = await getSession(token);
	} catch {
		clearSessionCookie(event.cookies);
		if (pathname.startsWith('/api/')) {
			return json(
				{ error: { message: 'Sesi tidak valid atau sudah berakhir. Silakan masuk kembali.' } },
				{ status: 401 }
			);
		}
		redirect(303, loginRedirect(pathname, search));
	}

	event.locals.user = session.user;
	event.locals.permissions = session.permissions;
	event.locals.sessionToken = token;

	if (!pathname.startsWith('/api/')) {
		const required = routePermission(pathname);
		if (required && !session.permissions.includes(required)) {
			redirect(303, `/forbidden?from=${encodeURIComponent(pathname)}`);
		}
	}

	return runWithAuth(token, () => resolve(event));
};
