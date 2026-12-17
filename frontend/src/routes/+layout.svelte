<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import favicon from '#lib/assets/favicon.svg';
	import type { LayoutProps } from './$types';
	import '../app.css';

	let { children }: LayoutProps = $props();

	const pathname = $derived(page.url.pathname);
	const isDashboard = $derived(pathname === '/');
	const isOnus = $derived(pathname === '/onus' || pathname.startsWith('/onus/'));
	const isAnomalies = $derived(pathname === '/anomalies' || pathname.startsWith('/anomalies/'));
	const isAlerts = $derived(pathname === '/alerts' || pathname.startsWith('/alerts/'));
	const isDevices = $derived(pathname === '/devices' || pathname.startsWith('/devices/'));
	const isSettings = $derived(pathname === '/settings' || pathname.startsWith('/settings/'));
	const isSettingsGeneral = $derived(pathname === '/settings');
	const isSettingsNotifications = $derived(
		pathname === '/settings/notifications' || pathname.startsWith('/settings/notifications/')
	);

	let settingsOpen = $state(false);
	$effect(() => {
		if (isSettings) {
			settingsOpen = true;
		}
	});
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

<div class="app-shell">
	<aside class="sidebar">
		<a class="brand" href={resolve('/')}>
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
				<span class="brand-name">Jaringanku</span>
				<span class="brand-sub">Network Monitor</span>
			</span>
		</a>

		<nav class="nav" aria-label="Navigasi utama">
			<p class="nav-label">Monitoring</p>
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
					<path
						d="M3 12h4l3-7 4 14 3-7h4"
						stroke-linecap="round"
						stroke-linejoin="round"
					/>
				</svg>
				Anomali
			</a>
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

			<p class="nav-label">Modul Sistem</p>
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
					</div>
				{/if}
			</div>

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

		<div class="sidebar-footer">
			<strong>Tahap 4 · Notifikasi WA & Telegram</strong>
			<p>Alert ONU dan interface online/offline melalui WhatsApp atau Telegram Bot.</p>
		</div>
	</aside>

	<main class="content">
		{@render children()}
	</main>
</div>
