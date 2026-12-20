<script lang="ts">
	import { onMount } from 'svelte';
	import { refreshAll } from '$app/navigation';
	import { resolve } from '$app/paths';
	import TablePagination from '#lib/components/TablePagination.svelte';
	import { formatDateTime, formatShortDateTime } from '#lib/format';
	import {
		alertSourceLabel,
		alertStatusLabel,
		type AlertSource,
		type AlertStatus
	} from '#lib/types';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();

	const REFRESH_SECONDS = 30;
	let secondsLeft = $state(REFRESH_SECONDS);
	let paused = $state(false);
	let refreshing = $state(false);
	let lastUpdated = $state<string | null>(null);

	let search = $state('');
	let sourceFilter = $state<'all' | AlertSource>('all');
	let statusFilter = $state<'all' | AlertStatus>('all');
	let page = $state(1);
	let pageSize = $state(20);

	const timeFormatter = new Intl.DateTimeFormat('id-ID', {
		hour: '2-digit',
		minute: '2-digit',
		second: '2-digit',
		hour12: false,
		timeZone: 'Asia/Jakarta'
	});

	async function refreshNow() {
		if (refreshing) return;
		refreshing = true;
		try {
			await refreshAll();
			lastUpdated = timeFormatter.format(new Date());
		} catch (err) {
			console.error('Gagal memperbarui notifikasi:', err);
		} finally {
			// Reset the countdown even on failure so a short outage does not
			// turn the timer into a retry loop.
			secondsLeft = REFRESH_SECONDS;
			refreshing = false;
		}
	}

	onMount(() => {
		const timer = setInterval(() => {
			if (paused || document.hidden) return;
			secondsLeft -= 1;
			if (secondsLeft <= 0) void refreshNow();
		}, 1000);

		const onVisibilityChange = () => {
			if (!document.hidden && !paused) void refreshNow();
		};
		document.addEventListener('visibilitychange', onVisibilityChange);

		return () => {
			clearInterval(timer);
			document.removeEventListener('visibilitychange', onVisibilityChange);
		};
	});

	const alerts = $derived(data.alerts);
	const counts = $derived({
		all: alerts.length,
		offline: alerts.filter((alert) => alert.status === 'offline').length,
		online: alerts.filter((alert) => alert.status === 'online').length,
		failed: alerts.filter(
			(alert) =>
				(!alert.sentToWa && Boolean(alert.error)) ||
				(!alert.sentToTelegram && Boolean(alert.telegramError))
		).length
	});
	const filteredAlerts = $derived.by(() => {
		const term = search.trim().toLowerCase();

		return alerts.filter((alert) => {
			const matchesSource = sourceFilter === 'all' || alert.source === sourceFilter;
			const matchesStatus = statusFilter === 'all' || alert.status === statusFilter;
			const matchesTerm =
				term === '' ||
				alert.deviceName.toLowerCase().includes(term) ||
				alert.subjectName.toLowerCase().includes(term) ||
				alert.subjectKey.toLowerCase().includes(term);

			return matchesSource && matchesStatus && matchesTerm;
		});
	});
	const totalPages = $derived(Math.max(1, Math.ceil(filteredAlerts.length / pageSize)));
	const currentPage = $derived(Math.min(Math.max(1, page), totalPages));
	const paginatedAlerts = $derived(
		filteredAlerts.slice((currentPage - 1) * pageSize, currentPage * pageSize)
	);

	$effect(() => {
		void [search, sourceFilter, statusFilter];
		page = 1;
	});

	const sourceFilters: { value: 'all' | AlertSource; label: string }[] = [
		{ value: 'all', label: 'Semua sumber' },
		{ value: 'onu', label: 'ONU' },
		{ value: 'interface', label: 'Interface' },
		{ value: 'subscriber', label: 'Pelanggan Aktif' },
		{ value: 'anomaly', label: 'Anomali' }
	];
	const statusFilters: { value: 'all' | AlertStatus; label: string }[] = [
		{ value: 'all', label: 'Semua status' },
		{ value: 'online', label: 'Online' },
		{ value: 'offline', label: 'Offline' },
		{ value: 'anomaly', label: 'Anomali' }
	];

	function channelDeliveryLabel(sent: boolean, err?: string): string {
		if (sent) return 'Terkirim';
		if (err) return 'Gagal';
		return 'Tidak aktif';
	}

	function channelDeliveryTone(sent: boolean, err?: string): 'online' | 'offline' | 'unknown' {
		if (sent) return 'online';
		if (err) return 'offline';
		return 'unknown';
	}

	function resetFilters() {
		search = '';
		sourceFilter = 'all';
		statusFilter = 'all';
	}
</script>

<svelte:head>
	<title>Notifikasi · {data.appName} NMS</title>
</svelte:head>

<div class="page-header">
	<div>
		<p class="eyebrow">Modul sistem</p>
		<h1>Notifikasi</h1>
		<p class="muted">
			Riwayat perubahan status ONU, interface, dan deteksi anomali (flapping/intermittent) yang
			terdeteksi collector, beserta hasil pengiriman ke WhatsApp dan Telegram.
		</p>
	</div>
	<div class="onu-head-actions">
		<a class="btn ghost" href={resolve('/settings/notifications')}>Pengaturan notifikasi</a>
		<a class="btn ghost" href={resolve('/devices')}>Kelola perangkat</a>
	</div>
</div>

{#if data.apiError}
	<div class="banner danger" role="alert">{data.apiError}</div>
{/if}

<div class="live-bar">
	<span class="live-status" class:paused>
		<span class="live-dot" aria-hidden="true"></span>
		Live
	</span>
	<span class="live-hint">
		Notifikasi ONU dan interface diperbarui otomatis setiap {REFRESH_SECONDS} detik.
		{#if lastUpdated}Terakhir {lastUpdated} WIB.{/if}
	</span>
	<span class="live-countdown">{paused ? 'Dijeda' : `${secondsLeft}s`}</span>
	<button class="btn small" type="button" onclick={() => (paused = !paused)}>
		{paused ? 'Lanjutkan' : 'Jeda'}
	</button>
	<button class="btn small" type="button" onclick={refreshNow} disabled={refreshing}>
		{refreshing ? 'Memuat…' : 'Refresh sekarang'}
	</button>
</div>

<div class="stats">
	<div class="stat">
		<p class="stat-label">Total notifikasi</p>
		<p class="stat-value">{counts.all}</p>
		<p class="stat-hint">Maksimal 200 kejadian terbaru</p>
	</div>
	<div class="stat offline">
		<p class="stat-label">Offline</p>
		<p class="stat-value">{counts.offline}</p>
		<p class="stat-hint">ONU atau interface terputus</p>
	</div>
	<div class="stat online">
		<p class="stat-label">Online kembali</p>
		<p class="stat-value">{counts.online}</p>
		<p class="stat-hint">Pemulihan koneksi</p>
	</div>
	<div class="stat unknown">
		<p class="stat-label">Gagal kirim</p>
		<p class="stat-value">{counts.failed}</p>
		<p class="stat-hint">Periksa gateway WA / Telegram</p>
	</div>
</div>

<section class="card">
	<div class="card-head">
		<div>
			<h2 class="card-title">Riwayat notifikasi</h2>
			<p class="card-subtitle">
				Transisi online/offline dari seluruh ONU OLT dan interface perangkat SNMP/MikroTik.
			</p>
		</div>
		<span class="chip">{filteredAlerts.length} dari {alerts.length} notifikasi</span>
	</div>

	<div class="toolbar">
		<label class="search">
			<svg
				width="16"
				height="16"
				viewBox="0 0 24 24"
				fill="none"
				stroke="currentColor"
				stroke-width="2"
			>
				<circle cx="11" cy="11" r="7" />
				<path d="M20 20l-3.2-3.2" stroke-linecap="round" />
			</svg>
			<input
				type="search"
				placeholder="Cari perangkat atau subjek…"
				aria-label="Cari notifikasi"
				bind:value={search}
			/>
		</label>

		<div class="filter-tabs" role="group" aria-label="Filter sumber alert">
			{#each sourceFilters as filter (filter.value)}
				<button
					type="button"
					class:active={sourceFilter === filter.value}
					aria-pressed={sourceFilter === filter.value}
					onclick={() => (sourceFilter = filter.value)}
				>
					{filter.label}
				</button>
			{/each}
		</div>

		<div class="filter-tabs" role="group" aria-label="Filter status alert">
			{#each statusFilters as filter (filter.value)}
				<button
					type="button"
					class:active={statusFilter === filter.value}
					aria-pressed={statusFilter === filter.value}
					onclick={() => (statusFilter = filter.value)}
				>
					{filter.label}
				</button>
			{/each}
		</div>
	</div>

	{#if alerts.length === 0}
		<div class="empty">
			<div class="empty-icon" aria-hidden="true">
				<svg
					width="26"
					height="26"
					viewBox="0 0 24 24"
					fill="none"
					stroke="currentColor"
					stroke-width="1.8"
				>
					<path d="M18 8a6 6 0 10-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9" stroke-linejoin="round" />
					<path d="M10 21h4" stroke-linecap="round" />
				</svg>
			</div>
			<h3>Belum ada notifikasi</h3>
			<p>
				Notifikasi akan muncul saat status ONU atau interface berubah menjadi online/offline.
				Pastikan collector berjalan dan gateway WhatsApp atau Telegram sudah dikonfigurasi.
			</p>
			<div class="empty-actions">
				<a class="btn primary" href={resolve('/settings/notifications')}>Atur notifikasi</a>
				<a class="btn ghost" href={resolve('/devices')}>Lihat perangkat</a>
			</div>
		</div>
	{:else if filteredAlerts.length === 0}
		<div class="empty">
			<h3>Tidak ada notifikasi yang cocok</h3>
			<p>Coba ubah kata kunci pencarian atau filter sumber/status.</p>
			<button class="btn ghost" type="button" onclick={resetFilters}>Reset filter</button>
		</div>
	{:else}
		<div class="table-wrap">
			<table class="alert-table">
				<thead>
					<tr>
						<th>Waktu</th>
						<th>Perangkat</th>
						<th>Sumber</th>
						<th>Subjek</th>
						<th>Status</th>
						<th>Pengiriman</th>
						<th>Pesan</th>
					</tr>
				</thead>
				<tbody>
					{#each paginatedAlerts as alert (alert.id)}
						<tr>
							<td class="mono" title={formatDateTime(alert.createdAt)}>
								{formatShortDateTime(alert.createdAt)} WIB
							</td>
							<td>
								<div class="device-cell">
									<a
										class="device-name"
										title={alert.deviceName || `Perangkat #${alert.deviceId}`}
										href={resolve('/devices/[id]', { id: String(alert.deviceId) })}
									>
										{alert.deviceName || `Perangkat #${alert.deviceId}`}
									</a>
								</div>
							</td>
							<td><span class="chip">{alertSourceLabel(alert.source)}</span></td>
							<td>
								<div class="device-cell">
									<span class="device-name" title={alert.subjectName}>{alert.subjectName}</span>
									{#if alert.subjectKey && alert.subjectKey !== alert.subjectName}
										<span class="device-ip" title={alert.subjectKey}>{alert.subjectKey}</span>
									{/if}
								</div>
							</td>
							<td>
								<span class={`status ${alert.status}`}>{alertStatusLabel(alert.status)}</span>
							</td>
							<td>
								<div class="alert-channels">
									<div class="alert-wa">
										<span class={`status ${channelDeliveryTone(alert.sentToWa, alert.error)}`}>
											WA: {channelDeliveryLabel(alert.sentToWa, alert.error)}
										</span>
										{#if alert.sentAt}
											<span class="device-ip" title={formatDateTime(alert.sentAt)}>
												{formatShortDateTime(alert.sentAt)}
											</span>
										{:else if alert.error}
											<span class="device-ip alert-error" title={alert.error}>{alert.error}</span>
										{/if}
									</div>
									<div class="alert-wa">
										<span
											class={`status ${channelDeliveryTone(alert.sentToTelegram, alert.telegramError)}`}
										>
											TG: {channelDeliveryLabel(alert.sentToTelegram, alert.telegramError)}
										</span>
										{#if alert.telegramSentAt}
											<span class="device-ip" title={formatDateTime(alert.telegramSentAt)}>
												{formatShortDateTime(alert.telegramSentAt)}
											</span>
										{:else if alert.telegramError}
											<span class="device-ip alert-error" title={alert.telegramError}>
												{alert.telegramError}
											</span>
										{/if}
									</div>
								</div>
							</td>
							<td>
								{#if alert.message}
									<details class="alert-payload">
										<summary>Lihat pesan</summary>
										<pre>{alert.message}</pre>
									</details>
								{:else}
									—
								{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
		<TablePagination
			totalItems={filteredAlerts.length}
			bind:page
			bind:pageSize
			pageSizeOptions={[10, 20, 50, 100]}
			itemLabel="notifikasi"
		/>
	{/if}
</section>
