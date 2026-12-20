<script lang="ts">
	import { onMount } from 'svelte';
	import { refreshAll } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { SvelteMap } from 'svelte/reactivity';
	import TablePagination from '#lib/components/TablePagination.svelte';
	import {
		formatDateTime,
		formatDbm,
		formatDurationSeconds,
		formatShortDateTime
	} from '#lib/format';
	import {
		anomalyCategoryLabel,
		anomalySeverityLabel,
		rxGrade,
		rxGradeLabel,
		type AnomalyCategory,
		type AnomalyItem,
		type AnomalySeverity,
		type AnomalyWindow
	} from '#lib/types';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();

	const REFRESH_SECONDS = 30;
	let secondsLeft = $state(REFRESH_SECONDS);
	let paused = $state(false);
	let refreshing = $state(false);
	let lastUpdated = $state<string | null>(null);

	let search = $state('');
	let categoryFilter = $state<'all' | AnomalyCategory>('all');
	let severityFilter = $state<'all' | AnomalySeverity>('all');
	let deviceFilter = $state<string>('all');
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
			console.error('Gagal memperbarui data anomali:', err);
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

	const report = $derived(data.report);
	const items = $derived(report.items);
	const summary = $derived(report.summary);

	const deviceOptions = $derived.by(() => {
		const map = new SvelteMap<number, string>();
		for (const item of items) {
			if (!map.has(item.deviceId)) {
				map.set(item.deviceId, item.deviceName || `Perangkat #${item.deviceId}`);
			}
		}
		return [...map.entries()]
			.map(([id, name]) => ({ id: String(id), name }))
			.sort((a, b) => a.name.localeCompare(b.name));
	});

	const filteredItems = $derived.by(() => {
		const term = search.trim().toLowerCase();
		return items.filter((item) => {
			if (categoryFilter !== 'all' && item.category !== categoryFilter) return false;
			if (severityFilter !== 'all' && item.severity !== severityFilter) return false;
			if (deviceFilter !== 'all' && String(item.deviceId) !== deviceFilter) return false;
			if (!term) return true;
			return (
				item.deviceName.toLowerCase().includes(term) ||
				item.subjectName.toLowerCase().includes(term) ||
				item.subjectKey.toLowerCase().includes(term) ||
				(item.identifier?.toLowerCase().includes(term) ?? false) ||
				(item.ponPort?.toLowerCase().includes(term) ?? false)
			);
		});
	});

	const totalPages = $derived(Math.max(1, Math.ceil(filteredItems.length / pageSize)));
	const currentPage = $derived(Math.min(Math.max(1, page), totalPages));
	const paginatedItems = $derived(
		filteredItems.slice((currentPage - 1) * pageSize, currentPage * pageSize)
	);

	$effect(() => {
		void [search, categoryFilter, severityFilter, deviceFilter, data.window];
		page = 1;
	});

	const windows: { value: AnomalyWindow; label: string }[] = [
		{ value: '1h', label: '1 Jam' },
		{ value: '6h', label: '6 Jam' },
		{ value: '24h', label: '24 Jam' },
		{ value: '7d', label: '7 Hari' }
	];

	const categoryTabs = $derived<{ value: 'all' | AnomalyCategory; label: string; count: number }[]>(
		[
			{ value: 'all', label: 'Semua', count: summary.total },
			{ value: 'pppoe', label: 'PPPoE', count: summary.pppoe },
			{ value: 'onu', label: 'ONU', count: summary.onu },
			{ value: 'interface', label: 'Interface', count: summary.interface }
		]
	);

	const severityTabs: { value: 'all' | AnomalySeverity; label: string }[] = [
		{ value: 'all', label: 'Semua tingkat' },
		{ value: 'flapping', label: 'Flapping' },
		{ value: 'intermittent', label: 'Intermittent' },
		{ value: 'unstable', label: 'Tidak Stabil' }
	];

	function statusBadgeClass(status: string): string {
		if (status === 'online') return 'online';
		if (status === 'offline') return 'offline';
		return 'unknown';
	}

	function statusText(status: string): string {
		if (status === 'online') return 'Online';
		if (status === 'offline') return 'Offline';
		return 'Tidak diketahui';
	}

	function identifierLabel(item: AnomalyItem): string {
		if (item.category === 'onu') return 'MAC';
		if (item.category === 'pppoe') return 'Caller ID';
		return 'ID';
	}

	function resetFilters() {
		search = '';
		categoryFilter = 'all';
		severityFilter = 'all';
		deviceFilter = 'all';
	}

	function windowLabel(value: AnomalyWindow): string {
		return windows.find((item) => item.value === value)?.label ?? value;
	}
</script>

<svelte:head>
	<title>Anomali &amp; Flapping · {data.appName} NMS</title>
</svelte:head>

<div class="page-header">
	<div>
		<p class="eyebrow">Monitoring · Deteksi anomali</p>
		<h1>Anomali &amp; Flapping</h1>
		<p class="muted">
			Deteksi koneksi PPPoE, perangkat ONU OLT, dan interface perangkat yang mengalami indikasi
			flapping, intermittent, atau tidak stabil.
		</p>
	</div>
	<div class="onu-head-actions">
		<a class="btn ghost" href={resolve('/onus')}>Monitoring ONU</a>
		<a class="btn ghost" href={resolve('/alerts')}>Riwayat notifikasi</a>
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
		Analisis anomali rentang <strong>{windowLabel(data.window)} terakhir</strong> diperbarui tiap
		{REFRESH_SECONDS} detik.
		{#if lastUpdated}Terakhir {lastUpdated} WIB.{/if}
	</span>
	<div class="range-tabs" role="navigation" aria-label="Pilih rentang analisis anomali">
		{#each windows as option (option.value)}
			<a
				class:active={data.window === option.value}
				href="{resolve('/anomalies')}?window={option.value}"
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

<div class="stats">
	<div class="stat offline">
		<p class="stat-label">Flapping (Kritis)</p>
		<p class="stat-value">{summary.flapping}</p>
		<p class="stat-hint">≥ 6 transisi atau putus-sambung cepat</p>
	</div>
	<div class="stat anomaly-warn">
		<p class="stat-label">Intermittent</p>
		<p class="stat-value">{summary.intermittent}</p>
		<p class="stat-hint">3–5 transisi putus-sambung berulang</p>
	</div>
	<div class="stat unknown">
		<p class="stat-label">Tidak Stabil</p>
		<p class="stat-value">{summary.unstable}</p>
		<p class="stat-hint">Sempat terputus lalu pulih (pantau)</p>
	</div>
	<div class="stat">
		<p class="stat-label">Total Terdeteksi</p>
		<p class="stat-value">{summary.total}</p>
		<p class="stat-hint">
			PPPoE: {summary.pppoe} · ONU: {summary.onu} · Interface: {summary.interface}
		</p>
	</div>
</div>

<section class="card">
	<div class="card-head">
		<div>
			<h2 class="card-title">Daftar Koneksi &amp; Perangkat Anomali</h2>
			<p class="card-subtitle">
				Diurutkan dari tingkat paling kritis (Flapping) dan frekuensi transisi tertinggi dalam
				{windowLabel(data.window).toLowerCase()} terakhir ({summary.totalTransitions} total transisi).
			</p>
		</div>
		<span class="chip">{filteredItems.length} dari {items.length} subjek</span>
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
				placeholder="Cari perangkat, PPPoE, ONU, MAC, atau Caller ID…"
				aria-label="Cari anomali"
				bind:value={search}
			/>
		</label>

		<div class="filter-tabs" role="group" aria-label="Filter kategori anomali">
			{#each categoryTabs as tab (tab.value)}
				<button
					type="button"
					class:active={categoryFilter === tab.value}
					aria-pressed={categoryFilter === tab.value}
					onclick={() => (categoryFilter = tab.value)}
				>
					{tab.label} ({tab.count})
				</button>
			{/each}
		</div>

		<div class="filter-tabs" role="group" aria-label="Filter tingkat anomali">
			{#each severityTabs as tab (tab.value)}
				<button
					type="button"
					class:active={severityFilter === tab.value}
					aria-pressed={severityFilter === tab.value}
					onclick={() => (severityFilter = tab.value)}
				>
					{tab.label}
				</button>
			{/each}
		</div>

		{#if deviceOptions.length > 1}
			<select
				class="pon-select"
				aria-label="Filter perangkat"
				bind:value={deviceFilter}
			>
				<option value="all">Semua perangkat</option>
				{#each deviceOptions as dev (dev.id)}
					<option value={dev.id}>{dev.name}</option>
				{/each}
			</select>
		{/if}
	</div>

	{#if items.length === 0}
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
					<path d="M20 6L9 17l-5-5" stroke-linecap="round" stroke-linejoin="round" />
				</svg>
			</div>
			<h3>Tidak ada anomali pada rentang {windowLabel(data.window).toLowerCase()} terakhir</h3>
			<p>
				Semua koneksi PPPoE, ONU OLT, dan interface perangkat terpantau stabil tanpa pola
				putus-sambung berulang. Coba perluas rentang waktu ke 24 Jam atau 7 Hari.
			</p>
			{#if data.window !== '7d'}
				<div class="empty-actions">
					<a class="btn primary" href="{resolve('/anomalies')}?window=7d">
						Lihat rentang 7 Hari
					</a>
				</div>
			{/if}
		</div>
	{:else if filteredItems.length === 0}
		<div class="empty">
			<h3>Tidak ada anomali yang cocok</h3>
			<p>Coba ubah kata kunci pencarian atau filter kategori/tingkat.</p>
			<button class="btn ghost" type="button" onclick={resetFilters}>Reset filter</button>
		</div>
	{:else}
		<div class="table-wrap">
			<table class="anomaly-table">
				<thead>
					<tr>
						<th>Indikasi</th>
						<th>Perangkat &amp; Subjek</th>
						<th>Status &amp; Optik</th>
						<th>Frekuensi</th>
						<th>Pola Transisi</th>
						<th>Terakhir</th>
					</tr>
				</thead>
				<tbody>
					{#each paginatedItems as item (`${item.deviceId}:${item.category}:${item.subjectKey}`)}
						{@const grade = item.category === 'onu' ? rxGrade(item.rxPowerDbm) : null}
						<tr>
							<td>
								<div class="anomaly-severity-cell" title={item.reason}>
									<div class="anomaly-badges-row">
										<span class={`anomaly-badge severity-${item.severity}`}>
											{anomalySeverityLabel(item.severity)}
										</span>
										<span class={`chip anomaly-cat cat-${item.category}`}>
											{anomalyCategoryLabel(item.category)}
										</span>
									</div>
									{#if item.category === 'onu' && item.rxPowerDbm !== undefined && item.rxPowerDbm !== null && item.rxPowerDbm < -27}
										<span class="onu-sub signal-bad">Redaman Rx lemah</span>
									{:else if item.avgCycleSeconds && item.avgCycleSeconds > 0}
										<span class="onu-sub">
											Jeda rata-rata {formatDurationSeconds(item.avgCycleSeconds)}
										</span>
									{/if}
								</div>
							</td>
							<td>
								<div class="device-cell">
									<strong class="onu-display-name" title={item.subjectName}>
										{item.subjectName}
									</strong>
									<div class="anomaly-meta">
										<a
											class="link small-link"
											href={resolve('/devices/[id]', { id: String(item.deviceId) })}
										>
											{item.deviceName}
										</a>
										{#if item.ponPort}
											<span class="onu-sub mono">· PON {item.ponPort}</span>
										{/if}
									</div>
									{#if item.identifier}
										<span class="device-ip mono">
											{identifierLabel(item)}: {item.identifier}
										</span>
									{/if}
								</div>
							</td>
							<td>
								<div class="anomaly-status-cell">
									<span class={`status ${statusBadgeClass(item.currentStatus)}`}>
										{statusText(item.currentStatus)}
									</span>
									{#if item.category === 'onu' && item.rxPowerDbm !== undefined && item.rxPowerDbm !== null}
										<span class="onu-sub mono">
											Rx {formatDbm(item.rxPowerDbm)}{item.txPowerDbm !== undefined &&
											item.txPowerDbm !== null
												? ` · Tx ${formatDbm(item.txPowerDbm)}`
												: ''}
										</span>
										{#if grade}
											<span class={`rx-grade grade-${grade.toLowerCase()}`}>
												<strong>{grade}</strong> · {rxGradeLabel(grade)}
											</span>
										{/if}
									{/if}
								</div>
							</td>
							<td class="mono">
								<div class="anomaly-freq-cell">
									<strong>{item.transitions}× transisi</strong>
									<span class="onu-sub">
										{item.offlineCount}× putus · {item.onlineCount}× pulih
									</span>
									<span class="onu-sub">{item.flapsPerHour}/jam</span>
								</div>
							</td>
							<td>
								<div class="anomaly-pattern-cell">
									<div
										class="flap-strip"
										aria-label={`${item.recentTransitions.length} transisi terbaru`}
									>
										{#each item.recentTransitions as tr, idx (`${tr.at}-${idx}`)}
											<span
												class={`flap-dot ${tr.status}`}
												title={`${tr.status === 'online' ? 'Online' : 'Offline'} · ${formatDateTime(tr.at)}`}
											></span>
										{/each}
									</div>
									{#if item.recentTransitions.length > 0}
										<details class="alert-payload">
											<summary>Riwayat ({item.recentTransitions.length})</summary>
											<ul class="flap-history">
												{#each [...item.recentTransitions].reverse() as tr, idx (`${tr.at}-rev-${idx}`)}
													<li>
														<span class={`flap-dot ${tr.status}`}></span>
														<strong>{tr.status === 'online' ? 'Online' : 'Offline'}</strong>
														<span class="mono">{formatDateTime(tr.at)}</span>
													</li>
												{/each}
											</ul>
										</details>
									{/if}
								</div>
							</td>
							<td class="mono">
								<div class="onu-duration">
									<span title={formatDateTime(item.lastEventAt)}>
										{formatShortDateTime(item.lastEventAt)} WIB
									</span>
									<span class="onu-sub" title={formatDateTime(item.firstEventAt)}>
										Awal: {formatShortDateTime(item.firstEventAt)}
									</span>
								</div>
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
		<TablePagination
			totalItems={filteredItems.length}
			bind:page
			bind:pageSize
			itemLabel="anomali"
		/>
	{/if}
</section>

<section class="card" style="margin-top: 18px;">
	<div class="card-head">
		<div>
			<h2 class="card-title">Kriteria Deteksi Anomali</h2>
			<p class="card-subtitle">
				Klasifikasi otomatis berdasarkan frekuensi perubahan status (online/offline) dalam rentang
				waktu terpilih.
			</p>
		</div>
	</div>
	<div class="anomaly-legend">
		<div class="anomaly-legend-item">
			<span class="anomaly-badge severity-flapping">Flapping</span>
			<p>
				Terjadi <strong>≥ 6 transisi</strong>, atau <strong>≥ 4 transisi</strong> dengan jeda
				rata-rata <strong>≤ 15 menit</strong>. Indikasi kuat kabel/konektor longgar, adaptor drop,
				atau redaman optik bermasalah.
			</p>
		</div>
		<div class="anomaly-legend-item">
			<span class="anomaly-badge severity-intermittent">Intermittent</span>
			<p>
				Terjadi <strong>3–5 transisi</strong> putus-sambung berulang dalam rentang waktu. Perlu
				pengecekan berkala pada jalur ODP/ONU atau sesi PPPoE pelanggan.
			</p>
		</div>
		<div class="anomaly-legend-item">
			<span class="anomaly-badge severity-unstable">Tidak Stabil</span>
			<p>
				Terjadi <strong>2 transisi</strong> (terputus lalu pulih kembali). Ditandai sebagai
				pantauan awal agar lonjakan gangguan cepat terdeteksi sebelum menjadi flapping.
			</p>
		</div>
	</div>
</section>
