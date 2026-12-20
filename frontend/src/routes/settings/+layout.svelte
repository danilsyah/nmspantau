<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import '#lib/styles/settings.css';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	const pathname = $derived(page.url.pathname);
	const permissions = $derived(dataPermissions());
	const isGeneral = $derived(pathname === '/settings');
	const isNotifications = $derived(
		pathname === '/settings/notifications' || pathname.startsWith('/settings/notifications/')
	);
	const isUsers = $derived(
		pathname === '/settings/users' || pathname.startsWith('/settings/users/')
	);
	const isRoles = $derived(
		pathname === '/settings/roles' || pathname.startsWith('/settings/roles/')
	);

	function dataPermissions(): string[] {
		return (page.data.permissions as string[] | undefined) ?? [];
	}

	const can = (permission: string) => permissions.includes(permission);
</script>

<nav class="settings-subnav" aria-label="Submenu Pengaturan">
	{#if can('settings.view')}
		<a
			class:active={isGeneral}
			href={resolve('/settings')}
			aria-current={isGeneral ? 'page' : undefined}
		>
			Umum &amp; Brand
		</a>
		<a
			class:active={isNotifications}
			href={resolve('/settings/notifications')}
			aria-current={isNotifications ? 'page' : undefined}
		>
			Pengaturan Notifikasi
		</a>
	{/if}
	{#if can('users.view')}
		<a
			class:active={isUsers}
			href={resolve('/settings/users')}
			aria-current={isUsers ? 'page' : undefined}
		>
			Manajemen Pengguna
		</a>
	{/if}
	{#if can('roles.view')}
		<a
			class:active={isRoles}
			href={resolve('/settings/roles')}
			aria-current={isRoles ? 'page' : undefined}
		>
			Peran &amp; Hak Akses
		</a>
	{/if}
</nav>

{@render children()}
