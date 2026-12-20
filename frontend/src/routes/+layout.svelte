<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import favicon from '#lib/assets/favicon.svg';
	import type { LayoutProps } from './$types';
	import '../app.css';

	let { data, children }: LayoutProps = $props();

	const pathname = $derived(page.url.pathname);
	const isLogin = $derived(pathname === '/login');
	const permissions = $derived(data.permissions ?? []);
	const can = (permission: string) => permissions.includes(permission);

	const isDashboard = $derived(pathname === '/');
	const isOnus = $derived(pathname === '/onus' || pathname.startsWith('/onus/'));
	const isSubscribers = $derived(
		pathname === '/subscribers' || pathname.startsWith('/subscribers/')
	);
	const isAnomalies = $derived(pathname === '/anomalies' || pathname.startsWith('/anomalies/'));
	const isAlerts = $derived(pathname === '/alerts' || pathname.startsWith('/alerts/'));
	const isReports = $derived(pathname === '/reports' || pathname.startsWith('/reports/'));
	const isTasks = $derived(pathname === '/tasks' || pathname.startsWith('/tasks/'));
	const isDevices = $derived(pathname === '/devices' || pathname.startsWith('/devices/'));
	const isSettings = $derived(pathname === '/settings' || pathname.startsWith('/settings/'));
	const isSettingsGeneral = $derived(pathname === '/settings');
	const isSettingsNotifications = $derived(
		pathname === '/settings/notifications' || pathname.startsWith('/settings/notifications/')
	);
	const isSettingsUsers = $derived(
		pathname === '/settings/users' || pathname.startsWith('/settings/users/')
	);
	const isSettingsRoles = $derived(
		pathname === '/settings/roles' || pathname.startsWith('/settings/roles/')
	);

	const canAccessSettings = $derived(
		can('settings.view') || can('users.view') || can('roles.view')
	);
	const userName = $derived(data.user?.name?.trim() || 'Pengguna');
	const initials = $derived(
		userName
			.split(/\s+/)
			.filter(Boolean)
			.slice(0, 2)
			.map((part) => part[0]?.toUpperCase() ?? '')
			.join('') || '?'
	);

	let settingsOpen = $derived(isSettings);
	let menuOpen = $state(false);

	afterNavigate(() => {
		menuOpen = false;
	});

	$effect(() => {
		document.body.style.overflow = menuOpen ? 'hidden' : '';
		return () => {
			document.body.style.overflow = '';
		};
	});

	function handleKeydown(event: KeyboardEvent) {
		if (event.key === 'Escape' && menuOpen) menuOpen = false;
	}
</script>

<svelte:window onkeydown={handleKeydown} />

<svelte:head>
	<link rel="icon" href={favicon} />
	<title>{data.appName} NMS</title>
</svelte:head>

{#if isLogin}
	<main class="login-shell">
		{@render children()}
	</main>
{:else}
	<div class="mobile-topbar">
		<button
			type="button"
			class="menu-toggle"
			aria-label="Buka menu navigasi"
			aria-expanded={menuOpen}
			aria-controls="app-sidebar"
			onclick={() => (menuOpen = !menuOpen)}
		>
			<svg
				width="20"
				height="20"
				viewBox="0 0 24 24"
				fill="none"
				stroke="currentColor"
				stroke-width="2"
				aria-hidden="true"
			>
				<path d="M4 7h16M4 12h16M4 17h16" stroke-linecap="round" />
			</svg>
		</button>
		<span class="mobile-brand">{data.appName}</span>
		{#if data.user}
			<span class="mobile-avatar" aria-hidden="true">{initials}</span>
		{/if}
	</div>

	<button
		type="button"
		class="sidebar-backdrop"
		class:visible={menuOpen}
		aria-label="Tutup menu navigasi"
		tabindex={menuOpen ? 0 : -1}
		onclick={() => (menuOpen = false)}
	></button>

	<div class="app-shell">
		<aside class="sidebar" class:open={menuOpen} id="app-sidebar">
			<div class="sidebar-head">
				<a class="brand" href={resolve('/')} onclick={() => (menuOpen = false)}>
					<span class="brand-mark" aria-hidden="true">
						<svg
							width="20"
							height="20"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
						>
							<circle cx="12" cy="5" r="2.5" />
							<circle cx="5" cy="19" r="2.5" />
							<circle cx="19" cy="19" r="2.5" />
							<path d="M12 7.5v4.5M12 12l-5.5 5M12 12l5.5 5" stroke-linecap="round" />
						</svg>
					</span>
					<span>
						<span class="brand-name">{data.appName}</span>
						<span class="brand-sub">Network Monitor</span>
					</span>
				</a>
				<button
					type="button"
					class="sidebar-close"
					aria-label="Tutup menu navigasi"
					onclick={() => (menuOpen = false)}
				>
					<svg
						width="18"
						height="18"
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="2"
						aria-hidden="true"
					>
						<path d="M6 6l12 12M18 6L6 18" stroke-linecap="round" />
					</svg>
				</button>
			</div>

			<nav class="nav" aria-label="Navigasi utama">
				<p class="nav-label">Monitoring</p>
				{#if can('dashboard.view')}
					<a
						class="nav-item"
						class:active={isDashboard}
						href={resolve('/')}
						aria-current={isDashboard ? 'page' : undefined}
					>
						<svg
							width="17"
							height="17"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
						>
							<rect x="3" y="3" width="7" height="7" rx="1.5" />
							<rect x="14" y="3" width="7" height="7" rx="1.5" />
							<rect x="3" y="14" width="7" height="7" rx="1.5" />
							<rect x="14" y="14" width="7" height="7" rx="1.5" />
						</svg>
						Dashboard
					</a>
				{/if}
				{#if can('onus.view')}
					<a
						class="nav-item"
						class:active={isOnus}
						href={resolve('/onus')}
						aria-current={isOnus ? 'page' : undefined}
					>
						<svg
							width="17"
							height="17"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
						>
							<path d="M5 12h14M12 5l7 7-7 7" stroke-linecap="round" stroke-linejoin="round" />
						</svg>
						ONU OLT
					</a>
				{/if}
				{#if can('subscribers.view')}
					<a
						class="nav-item"
						class:active={isSubscribers}
						href={resolve('/subscribers')}
						aria-current={isSubscribers ? 'page' : undefined}
					>
						<svg
							width="17"
							height="17"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
						>
							<path d="M16 21v-2a4 4 0 00-4-4H6a4 4 0 00-4 4v2" stroke-linecap="round" />
							<circle cx="9" cy="7" r="4" />
							<path d="M22 21v-2a4 4 0 00-3-3.87M16 3.13a4 4 0 010 7.75" stroke-linecap="round" />
						</svg>
						Pelanggan Aktif
					</a>
				{/if}
				{#if can('anomalies.view')}
					<a
						class="nav-item"
						class:active={isAnomalies}
						href={resolve('/anomalies')}
						aria-current={isAnomalies ? 'page' : undefined}
					>
						<svg
							width="17"
							height="17"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
						>
							<path d="M3 12h4l3-7 4 14 3-7h4" stroke-linecap="round" stroke-linejoin="round" />
						</svg>
						Anomali
					</a>
				{/if}
				{#if can('alerts.view')}
					<a
						class="nav-item"
						class:active={isAlerts}
						href={resolve('/alerts')}
						aria-current={isAlerts ? 'page' : undefined}
					>
						<svg
							width="17"
							height="17"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
						>
							<path d="M18 8a6 6 0 10-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9" stroke-linejoin="round" />
							<path d="M10 21h4" stroke-linecap="round" />
						</svg>
						Notifikasi
					</a>
				{/if}
				{#if can('reports.view')}
					<a
						class="nav-item"
						class:active={isReports}
						href={resolve('/reports')}
						aria-current={isReports ? 'page' : undefined}
					>
						<svg
							width="17"
							height="17"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
						>
							<path d="M3 3v18h18" stroke-linecap="round" stroke-linejoin="round" />
							<path d="M7 14l4-4 3 3 5-6" stroke-linecap="round" stroke-linejoin="round" />
						</svg>
						Laporan NOC
					</a>
				{/if}
				{#if can('tasks.view')}
					<a
						class="nav-item"
						class:active={isTasks}
						href={resolve('/tasks')}
						aria-current={isTasks ? 'page' : undefined}
					>
						<svg
							width="17"
							height="17"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
						>
							<rect x="3" y="4" width="6" height="16" rx="1.5" />
							<rect x="10.5" y="4" width="6" height="11" rx="1.5" />
							<rect x="18" y="4" width="3" height="7" rx="1" />
						</svg>
						Tugas NOC
					</a>
				{/if}

				{#if can('devices.view') || canAccessSettings}
					<p class="nav-label">Modul Sistem</p>
				{/if}
				{#if can('devices.view')}
					<a
						class="nav-item"
						class:active={isDevices}
						href={resolve('/devices')}
						aria-current={isDevices ? 'page' : undefined}
					>
						<svg
							width="17"
							height="17"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
						>
							<rect x="3" y="4" width="18" height="6" rx="2" />
							<rect x="3" y="14" width="18" height="6" rx="2" />
							<path d="M7 7h.01M7 17h.01" stroke-linecap="round" stroke-width="2.4" />
						</svg>
						Perangkat
					</a>
				{/if}
				{#if canAccessSettings}
					<div class="nav-group" class:open={settingsOpen}>
						<button
							type="button"
							class="nav-item nav-group-toggle"
							class:active-parent={isSettings}
							aria-expanded={settingsOpen}
							onclick={() => (settingsOpen = !settingsOpen)}
						>
							<svg
								width="17"
								height="17"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
							>
								<circle cx="12" cy="12" r="3" />
								<path
									d="M19.4 15a1.7 1.7 0 00.34 1.87l.06.06a2 2 0 11-2.83 2.83l-.06-.06a1.7 1.7 0 00-1.87-.34 1.7 1.7 0 00-1 1.55V21a2 2 0 11-4 0v-.09a1.7 1.7 0 00-1.11-1.55 1.7 1.7 0 00-1.87.34l-.06.06a2 2 0 11-2.83-2.83l.06-.06a1.7 1.7 0 00.34-1.87 1.7 1.7 0 00-1.55-1H3a2 2 0 110-4h.09a1.7 1.7 0 001.55-1.11 1.7 1.7 0 00-.34-1.87l-.06-.06a2 2 0 112.83-2.83l.06.06a1.7 1.7 0 001.87.34H9a1.7 1.7 0 001-1.55V3a2 2 0 114 0v.09a1.7 1.7 0 001 1.55 1.7 1.7 0 001.87-.34l.06-.06a2 2 0 112.83 2.83l-.06.06a1.7 1.7 0 00-.34 1.87V9a1.7 1.7 0 001.55 1H21a2 2 0 110 4h-.09a1.7 1.7 0 00-1.55 1z"
									stroke-linejoin="round"
								/>
							</svg>
							<span>Pengaturan</span>
							<svg
								class="nav-chevron"
								width="14"
								height="14"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2.2"
								aria-hidden="true"
							>
								<path d="M9 6l6 6-6 6" stroke-linecap="round" stroke-linejoin="round" />
							</svg>
						</button>

						{#if settingsOpen}
							<div class="nav-submenu" role="group" aria-label="Submenu Pengaturan">
								{#if can('settings.view')}
									<a
										class="nav-subitem"
										class:active={isSettingsGeneral}
										href={resolve('/settings')}
										aria-current={isSettingsGeneral ? 'page' : undefined}
									>
										Umum &amp; Brand
									</a>
									<a
										class="nav-subitem"
										class:active={isSettingsNotifications}
										href={resolve('/settings/notifications')}
										aria-current={isSettingsNotifications ? 'page' : undefined}
									>
										Pengaturan Notifikasi
									</a>
								{/if}
								{#if can('users.view')}
									<a
										class="nav-subitem"
										class:active={isSettingsUsers}
										href={resolve('/settings/users')}
										aria-current={isSettingsUsers ? 'page' : undefined}
									>
										Manajemen Pengguna
									</a>
								{/if}
								{#if can('roles.view')}
									<a
										class="nav-subitem"
										class:active={isSettingsRoles}
										href={resolve('/settings/roles')}
										aria-current={isSettingsRoles ? 'page' : undefined}
									>
										Peran &amp; Hak Akses
									</a>
								{/if}
							</div>
						{/if}
					</div>
				{/if}

				<p class="nav-label">Tahap berikutnya</p>
				<span class="nav-item disabled">
					<svg
						width="17"
						height="17"
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="2"
					>
						<path d="M12 3v18M3 12h18" stroke-linecap="round" />
						<circle cx="12" cy="12" r="3" />
					</svg>
					Peta FTTH
					<span class="soon">Soon</span>
				</span>
			</nav>

			{#if data.user}
				<div class="sidebar-footer sidebar-user">
					<div class="user-identity">
						<span class="user-avatar" aria-hidden="true">{initials}</span>
						<span class="user-copy">
							<span class="user-name-row">
								<strong>{data.user.name}</strong>
								<span class="user-role">{data.user.roleName || 'Tanpa peran'}</span>
							</span>
							<span class="user-email">{data.user.email}</span>
						</span>
					</div>
					<form method="POST" action="/logout">
						<button class="sidebar-logout" type="submit">
							<svg
								width="15"
								height="15"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
								aria-hidden="true"
							>
								<path
									d="M9 21H5a2 2 0 01-2-2V5a2 2 0 012-2h4M16 17l5-5-5-5M21 12H9"
									stroke-linecap="round"
									stroke-linejoin="round"
								/>
							</svg>
							Keluar
						</button>
					</form>
				</div>
			{/if}
		</aside>

		<main class="content">
			{@render children()}
		</main>
	</div>
{/if}
