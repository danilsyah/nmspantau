<script lang="ts">
	import { onMount } from 'svelte';
	import { refreshAll } from '$app/navigation';
	import { resolve } from '$app/paths';
	import SubscriberTrendChart from '#lib/components/SubscriberTrendChart.svelte';
	import TablePagination from '#lib/components/TablePagination.svelte';
	import {
		formatBps,
		formatClock,
		formatDateTime,
		formatDurationSeconds,
		formatShortDateTime
	} from '#lib/format';
	import type { SubscriberRange, SubscriberService, SubscriberSession } from '#lib/types';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();

	const REFRESH_SECONDS = 30;
	let secondsLeft = $state(REFRESH_SECONDS);
	let paused = $state(false);
	let refreshing = $state(false);
	let lastUpdated = $state<string | null>(null);

	let search = $state('');
	let serviceFilter = $state<'all' | SubscriberService>('all');
	let sortBy = $state<'uptime' | 'username' | 'traffic'>('uptime');
	let sortDir = $state<'asc' | 'desc'>('asc');
	let page = $state(1);
	let pageSize = $state(25);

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
			console.error('Gagal memperbarui pelanggan aktif:', err);
		} finally {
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

	const snapshot = $derived(data.snapshot);
	const summary = $derived(
		snapshot?.summary ?? {
			total: 0,
			pppoe: 0,
			hotspot: 0,
			routerCount: 0,
			unreachableRouters: 0
		}
	);
	const routers = $derived(snapshot?.routers ?? []);
	const sessions = $derived(snapshot?.sessions ?? []);
	const trend = $derived(snapshot?.trend ?? []);

	const unreachableRouters = $derived(
		routers.filter(
			(router) => !router.reachable && (data.deviceId === 0 || router.deviceId === data.deviceId)
		)
	);

	const peakTrend = $derived.by(() => {
		let peakPPPoE = 0;
		let peakHotspot = 0;
		for (const pt of trend) {
			if (pt.pppoeCount > peakPPPoE) peakPPPoE = pt.pppoeCount;
			if (pt.hotspotCount > peakHotspot) peakHotspot = pt.hotspotCount;
		}
		return { pppoe: peakPPPoE, hotspot: peakHotspot };
	});

	function sessionTraffic(item: SubscriberSession): number {
		return (item.rxBps ?? 0) + (item.txBps ?? 0);
	}

	const filteredSessions = $derived.by(() => {
		const term = search.trim().toLowerCase();
		const list = sessions.filter((item) => {
			if (serviceFilter !== 'all' && item.serviceType !== serviceFilter) return false;
			if (term === '') return true;
			return (
				item.username.toLowerCase().includes(term) ||
				item.ipAddress.toLowerCase().includes(term) ||
				item.callerId.toLowerCase().includes(term) ||
				item.deviceName.toLowerCase().includes(term)
			);
		});

		const dir = sortDir === 'asc' ? 1 : -1;
		return [...list].sort((a, b) => {
			if (sortBy === 'username') {
				const cmp = a.username.localeCompare(b.username, 'id-ID', { numeric: true });
				return cmp !== 0 ? cmp * dir : (a.uptimeSeconds - b.uptimeSeconds) * dir;
			}
			if (sortBy === 'traffic') {
				const diff = sessionTraffic(a) - sessionTraffic(b);
				return diff !== 0 ? diff * dir : a.username.localeCompare(b.username, 'id-ID');
			}
			const diff = a.uptimeSeconds - b.uptimeSeconds;
			return diff !== 0 ? diff * dir : a.username.localeCompare(b.username, 'id-ID');
		});
	});

	const totalPages = $derived(Math.max(1, Math.ceil(filteredSessions.length / pageSize)));
	const currentPage = $derived(Math.min(Math.max(1, page), totalPages));
	const paginatedSessions = $derived(
		filteredSessions.slice((currentPage - 1) * pageSize, currentPage * pageSize)
	);

	$effect(() => {
		void [search, serviceFilter, sortBy, sortDir, data.deviceId];
		page = 1;
	});

	const ranges: { value: SubscriberRange; label: string }[] = [
		{ value: '1h', label: '1 Jam' },
		{ value: '6h', label: '6 Jam' },
		{ value: '24h', label: '24 Jam' }
	];

	function queryParams(nextRange: SubscriberRange, nextDeviceId: number): string {
		const parts: string[] = [];
		if (nextRange !== '1h') parts.push(`range=${encodeURIComponent(nextRange)}`);
		if (nextDeviceId > 0) parts.push(`deviceId=${nextDeviceId}`);
		return parts.length > 0 ? `?${parts.join('&')}` : '';
	}

	function toggleSort(column: 'uptime' | 'username' | 'traffic') {
		if (sortBy === column) {
			sortDir = sortDir === 'asc' ? 'desc' : 'asc';
			return;
		}
		sortBy = column;
		sortDir = column === 'traffic' ? 'desc' : 'asc';
	}

	function sortIndicator(column: 'uptime' | 'username' | 'traffic'): string {
		if (sortBy !== column) return '↕';
		return sortDir === 'asc' ? '↑' : '↓';
	}

	function rangeLabel(value: SubscriberRange): string {
		return ranges.find((r) => r.value === value)?.label ?? value;
	}

	function resetFilters() {
		search = '';
		serviceFilter = 'all';
		sortBy = 'uptime';
		sortDir = 'asc';
	}
</script>

<svelte:head>
	<title>Pelanggan Aktif · {data.appName} NMS</title>
</svelte:head>

<div class="page-header">
	<div>
		<p class="eyebrow">Monitoring · Sesi Aktif</p>
		<h1>Pelanggan Aktif</h1>
		<p class="muted">
			Pantau jumlah pelanggan PPPoE &amp; Hotspot yang sedang terhubung, durasi uptime, waktu login,
			serta trafik real-time dari router MikroTik.
		</p>
	</div>
	<div class="onu-head-actions">
		<a class="btn ghost" href={resolve('/anomalies')}>Anomali &amp; Flapping</a>
		<a class="btn ghost" href={resolve('/alerts')}>Riwayat notifikasi</a>
	</div>
</div>

{#if data.apiError}
	<div class="banner danger" role="alert">{data.apiError}</div>
{/if}

{#each unreachableRouters as router (router.deviceId)}
	<div class="banner warn" role="status">
		<strong>{router.deviceName}</strong> tidak terjangkau.
		{#if router.lastSyncedAt}
			Data terakhir {formatClock(router.lastSyncedAt)} · router tidak terjangkau (sesi dikosongkan
			otomatis bila offline &gt; 10 menit).
		{:else}
			Belum ada snapshot sesi aktif yang tersimpan dari router ini.
		{/if}
	</div>
{/each}

<div class="live-bar">
	<span class="live-status" class:paused>
		<span class="live-dot" aria-hidden="true"></span>
		Live
	</span>
	<span class="live-hint">
		Snapshot sesi aktif diperbarui collector tiap {REFRESH_SECONDS} detik · grafik tren
		<strong>{rangeLabel(data.range).toLowerCase()} terakhir</strong>.
		{#if lastUpdated}Terakhir {lastUpdated} WIB.{/if}
	</span>
	<div class="range-tabs" role="navigation" aria-label="Pilih rentang grafik pelanggan aktif">
		{#each ranges as option (option.value)}
			<a
				class:active={data.range === option.value}
				href="{resolve('/subscribers')}{queryParams(option.value, data.deviceId)}"
			>
				{option.label}
			</a>
		{/each}
	</div>
	<span class="live-countdown">{paused ? 'Dijeda' : `${secondsLeft}s`}</span>
	<button class="btn small" type="button" onclick={() => (paused = !paused)}>
		{paused ? 'Lanjutkan' : 'Jeda'}
	</button>
	<button class="btn small" type="button" onclick={refreshNow} disabled={refreshing}>
		{refreshing ? 'Memuat…' : 'Refresh'}
	</button>
</div>

<section class="stats" aria-label="Ringkasan pelanggan aktif">
	<article class="stat">
		<p class="stat-label">Total Pelanggan Aktif</p>
		<p class="stat-value">{summary.total}</p>
		<p class="stat-hint">Gabungan PPPoE &amp; Hotspot aktif</p>
	</article>
	<article class="stat online">
		<p class="stat-label">PPPoE Aktif</p>
		<p class="stat-value">{summary.pppoe}</p>
		<p class="stat-hint">Puncak {rangeLabel(data.range).toLowerCase()}: {peakTrend.pppoe} sesi</p>
	</article>
	<article class="stat anomaly-warn">
		<p class="stat-label">Hotspot Aktif</p>
		<p class="stat-value">{summary.hotspot}</p>
		<p class="stat-hint">
			Puncak {rangeLabel(data.range).toLowerCase()}: {peakTrend.hotspot} sesi
		</p>
	</article>
	<article class="stat" class:offline={summary.unreachableRouters > 0}>
		<p class="stat-label">Router Terpantau</p>
		<p class="stat-value">{summary.routerCount}</p>
		<p class="stat-hint">
			{#if summary.unreachableRouters > 0}
				{summary.unreachableRouters} router tidak terjangkau
			{:else if summary.routerCount > 0}
				Semua router API/REST online
			{:else}
				Belum ada router API/REST
			{/if}
		</p>
	</article>
</section>

<section class="card traffic-card">
	<div class="card-head">
		<div>
			<h2 class="card-title">Tren Jumlah Pelanggan Aktif</h2>
			<p class="card-subtitle">
				Perubahan jumlah sesi PPPoE dan Hotspot dalam {rangeLabel(data.range).toLowerCase()}
				terakhir. Jeda kosong menandakan router tidak terjangkau.
			</p>
		</div>
		<div class="traffic-summary" style="padding: 0; border: 0; background: transparent;">
			<div class="traffic-metric tx">
				<span class="legend-dot tx"></span>
				<span class="traffic-metric-label">PPPoE</span>
				<strong>{summary.pppoe}</strong>
			</div>
			<div class="traffic-metric rx">
				<span class="legend-dot rx"></span>
				<span class="traffic-metric-label">Hotspot</span>
				<strong>{summary.hotspot}</strong>
			</div>
		</div>
	</div>

	<SubscriberTrendChart points={trend} range={data.range} />
</section>

<section class="card">
	<div class="card-head">
		<div>
			<h2 class="card-title">Daftar Pelanggan Aktif</h2>
			<p class="card-subtitle">
				Default diurutkan dari uptime terpendek agar pelanggan yang baru reconnect langsung
				terlihat.
			</p>
		</div>
		<span class="chip">{filteredSessions.length} dari {sessions.length} sesi</span>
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
				placeholder="Cari username, alamat IP, Caller ID / MAC, atau router…"
				aria-label="Cari pelanggan aktif"
				bind:value={search}
			/>
		</label>

		<div class="filter-tabs" role="group" aria-label="Filter tipe layanan">
			<button
				type="button"
				class:active={serviceFilter === 'all'}
				aria-pressed={serviceFilter === 'all'}
				onclick={() => (serviceFilter = 'all')}
			>
				Semua ({sessions.length})
			</button>
			<button
				type="button"
				class:active={serviceFilter === 'pppoe'}
				aria-pressed={serviceFilter === 'pppoe'}
				onclick={() => (serviceFilter = 'pppoe')}
			>
				PPPoE ({summary.pppoe})
			</button>
			<button
				type="button"
				class:active={serviceFilter === 'hotspot'}
				aria-pressed={serviceFilter === 'hotspot'}
				onclick={() => (serviceFilter = 'hotspot')}
			>
				Hotspot ({summary.hotspot})
			</button>
		</div>

		{#if routers.length > 0}
			<form method="GET" action={resolve('/subscribers')}>
				{#if data.range !== '1h'}
					<input type="hidden" name="range" value={data.range} />
				{/if}
				<select
					class="pon-select"
					name="deviceId"
					aria-label="Filter router"
					value={data.deviceId > 0 ? String(data.deviceId) : ''}
					onchange={(event) => event.currentTarget.form?.submit()}
				>
					<option value="">Semua router ({routers.length})</option>
					{#each routers as router (router.deviceId)}
						<option value={String(router.deviceId)}>
							{router.deviceName}{router.reachable ? '' : ' (tidak terjangkau)'}
						</option>
					{/each}
				</select>
			</form>
		{/if}
	</div>

	{#if sessions.length === 0}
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
					<path d="M16 21v-2a4 4 0 00-4-4H6a4 4 0 00-4 4v2" stroke-linecap="round" />
					<circle cx="9" cy="7" r="4" />
					<path d="M22 21v-2a4 4 0 00-3-3.87M16 3.13a4 4 0 010 7.75" stroke-linecap="round" />
				</svg>
			</div>
			<h3>Belum ada sesi pelanggan aktif</h3>
			<p>
				{#if routers.length === 0}
					Tambahkan perangkat bertipe <strong>Router</strong> dengan koneksi RouterOS API atau REST
					API agar sesi PPPoE dan Hotspot mulai dipantau.
				{:else}
					Tidak ada sesi PPPoE maupun Hotspot aktif pada router terpilih, atau collector sedang
					menunggu siklus polling berikutnya.
				{/if}
			</p>
		</div>
	{:else if filteredSessions.length === 0}
		<div class="empty">
			<h3>Tidak ada pelanggan yang cocok</h3>
			<p>Ubah kata kunci pencarian atau reset filter untuk melihat seluruh sesi aktif.</p>
			<button class="btn small" type="button" onclick={resetFilters}>Reset filter</button>
		</div>
	{:else}
		<div class="table-wrap">
			<table class="data-table">
				<thead>
					<tr>
						<th>
							<button class="sort-button" type="button" onclick={() => toggleSort('username')}>
								Pelanggan <span class="muted">{sortIndicator('username')}</span>
							</button>
						</th>
						<th>Layanan &amp; Router</th>
						<th>Alamat IP</th>
						<th>Caller ID / MAC</th>
						<th>
							<button class="sort-button" type="button" onclick={() => toggleSort('uptime')}>
								Uptime &amp; Login <span class="muted">{sortIndicator('uptime')}</span>
							</button>
						</th>
						<th>
							<button class="sort-button" type="button" onclick={() => toggleSort('traffic')}>
								Trafik (Rx / Tx) <span class="muted">{sortIndicator('traffic')}</span>
							</button>
						</th>
					</tr>
				</thead>
				<tbody>
					{#each paginatedSessions as item (`${item.deviceId}-${item.serviceType}-${item.sessionKey}`)}
						<tr>
							<td>
								<div class="device-cell">
									<span class="device-name">{item.username}</span>
								</div>
							</td>
							<td>
								<div class="onu-duration">
									<span>
										<span
											class="chip"
											class:sub-pppoe={item.serviceType === 'pppoe'}
											class:sub-hotspot={item.serviceType === 'hotspot'}
										>
											{item.serviceType === 'pppoe' ? 'PPPoE' : 'Hotspot'}
										</span>
									</span>
									<a class="onu-sub" href={resolve('/devices/[id]', { id: String(item.deviceId) })}>
										{item.deviceName}
									</a>
								</div>
							</td>
							<td class="mono">{item.ipAddress || '—'}</td>
							<td class="mono">{item.callerId || '—'}</td>
							<td>
								<div class="onu-duration">
									<span class="mono"><strong>{formatDurationSeconds(item.uptimeSeconds)}</strong></span>
									<span class="onu-sub mono" title={formatDateTime(item.startedAt)}>
										Login: {formatShortDateTime(item.startedAt)} WIB
									</span>
								</div>
							</td>
							<td>
								<div class="onu-duration mono">
									<span>Rx: {formatBps(item.rxBps)}</span>
									<span class="onu-sub">Tx: {formatBps(item.txBps)}</span>
								</div>
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
		<TablePagination
			totalItems={filteredSessions.length}
			bind:page
			bind:pageSize
			itemLabel="sesi"
		/>
	{/if}
</section>
