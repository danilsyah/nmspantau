<script lang="ts">
	import { resolve } from '$app/paths';
	import type { PageData } from './$types';
	import StatGrid from '#lib/components/StatGrid.svelte';
	import TablePagination from '#lib/components/TablePagination.svelte';
	import TrafficChart from '#lib/components/TrafficChart.svelte';
	import {
		formatBps,
		formatDateTime,
		formatDurationSeconds,
		formatLatency,
		formatPercent,
		formatShortDateTime
	} from '#lib/format';
	import { createLiveRefresh } from '#lib/liveRefresh.svelte';
	import { pingStatusLabel, statusLabel, typeLabel, type PingDeviceTargetHealth } from '#lib/types';

	type PingGroup = {
		deviceId: number;
		deviceName: string;
		deviceIp: string;
		targets: PingDeviceTargetHealth[];
	};

	let { data }: { data: PageData } = $props();

	const live = createLiveRefresh(30);

	const devices = $derived(data.devices);
	const traffic = $derived(data.traffic);
	const pingHealth = $derived(data.pingHealth);
	let ifaceSearch = $state('');
	const selectedInterfaces = $derived(
		data.devices.some((device) => device.id === data.device)
			? data.interfaces.filter((item) => item.deviceId === data.device)
			: []
	);
	const filteredInterfaces = $derived(
		selectedInterfaces.filter((item) =>
			item.name.toLowerCase().includes(ifaceSearch.trim().toLowerCase())
		)
	);
	const selectedDeviceName = $derived(
		devices.find((device) => device.id === data.device)?.name ?? null
	);

	function rangeQuery(range: string): string {
		const parts: string[] = [];
		if (range !== '1h') parts.push(`range=${encodeURIComponent(range)}`);
		if (data.device !== 0) {
			parts.push(`device=${data.device}`);
			if (data.iface) parts.push(`iface=${encodeURIComponent(data.iface)}`);
		}
		return parts.join('&');
	}
	const latestTraffic = $derived(traffic.at(-1) ?? null);
	const peakTraffic = $derived(
		traffic.reduce((peak, point) => Math.max(peak, point.rxBps, point.txBps), 0)
	);
	const pingGroups = $derived.by(() => {
		const ipById: Record<number, string> = {};
		for (const d of devices) {
			ipById[d.id] = d.ipAddress;
		}
		const groupById: Record<number, PingGroup> = {};
		const groups: PingGroup[] = [];
		for (const target of pingHealth) {
			let group = groupById[target.deviceId];
			if (!group) {
				group = {
					deviceId: target.deviceId,
					deviceName: target.deviceName,
					deviceIp: ipById[target.deviceId] ?? '',
					targets: []
				};
				groupById[target.deviceId] = group;
				groups.push(group);
			}
			group.targets.push(target);
		}
		return groups;
	});

	let selectedDeviceId = $state<number | null>(null);
	const selectedGroup = $derived(
		pingGroups.find((group) => group.deviceId === selectedDeviceId) ?? pingGroups[0] ?? null
	);

	const healthSummary = $derived({
		ok: selectedGroup?.targets.filter((target) => target.status === 'ok').length ?? 0,
		degraded: selectedGroup?.targets.filter((target) => target.status === 'degraded').length ?? 0,
		down: selectedGroup?.targets.filter((target) => target.status === 'down').length ?? 0,
		unknown: selectedGroup?.targets.filter((target) => target.status === 'unknown').length ?? 0
	});
	const counts = $derived({
		all: devices.length,
		online: devices.filter((device) => device.status === 'online').length,
		offline: devices.filter((device) => device.status === 'offline').length,
		unknown: devices.filter((device) => device.status === 'unknown').length
	});

	let devicePage = $state(1);
	let devicePageSize = $state(5);

	const sortedDevices = $derived(
		[...devices].sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime())
	);
	const deviceTotalPages = $derived(Math.max(1, Math.ceil(sortedDevices.length / devicePageSize)));
	const deviceCurrentPage = $derived(Math.min(Math.max(1, devicePage), deviceTotalPages));
	const recentDevices = $derived(
		sortedDevices.slice(
			(deviceCurrentPage - 1) * devicePageSize,
			deviceCurrentPage * devicePageSize
		)
	);
</script>

<svelte:head>
	<title>Dashboard · {data.appName} NMS</title>
</svelte:head>

<div class="page-header">
	<div>
		<p class="eyebrow">Ringkasan jaringan</p>
		<h1>Dashboard</h1>
		<p class="muted">Pantau kesehatan perangkat inti RT/RWNet dari satu tempat.</p>
	</div>
	<a class="btn primary" href={resolve('/devices')}>
		<svg
			width="16"
			height="16"
			viewBox="0 0 24 24"
			fill="none"
			stroke="currentColor"
			stroke-width="2"
		>
			<rect x="3" y="4" width="18" height="6" rx="2" />
			<rect x="3" y="14" width="18" height="6" rx="2" />
			<path d="M7 7h.01M7 17h.01" stroke-linecap="round" stroke-width="2.4" />
		</svg>
		Kelola perangkat
	</a>
</div>

{#if data.apiError}
	<div class="banner danger" role="alert">{data.apiError}</div>
{/if}

<div class="live-bar">
	<span class="live-status" class:paused={live.paused}>
		<span class="live-dot" aria-hidden="true"></span>
		Live
	</span>
	<span class="live-hint">
		Trafik & latency diperbarui otomatis setiap {live.intervalSeconds} detik tanpa refresh browser.
		{#if live.lastUpdated}Terakhir {live.lastUpdated} WIB.{/if}
	</span>
	<span class="live-countdown">{live.paused ? 'Dijeda' : `${live.secondsLeft}s`}</span>
	<button class="btn small" type="button" onclick={live.refreshNow} disabled={live.refreshing}>
		{live.refreshing ? 'Memuat…' : 'Refresh sekarang'}
	</button>
	<button class="btn small ghost" type="button" onclick={live.togglePause}>
		{live.paused ? 'Lanjutkan' : 'Jeda'}
	</button>
</div>

<StatGrid
	label="Statistik perangkat"
	items={[
		{ label: 'Total perangkat', value: counts.all, hint: 'Terdaftar di inventaris', tone: 'primary' },
		{ label: 'Online', value: counts.online, hint: 'Terhubung ke collector', tone: 'success' },
		{ label: 'Offline', value: counts.offline, hint: 'Perlu perhatian operator', tone: 'danger' },
		{ label: 'Belum terpantau', value: counts.unknown, hint: 'Menunggu polling SNMP', tone: 'warning' }
	]}
/>

{#if data.subscriberSummary || data.taskSummary}
	<div class="dashboard-quick-bars">
		{#if data.subscriberSummary}
			<a class="subscriber-summary-bar" href={resolve('/subscribers')}>
				<div class="subscriber-summary-main">
					<span class="subscriber-summary-eyebrow">Pelanggan Aktif</span>
					<div class="subscriber-summary-counts">
						<strong>{data.subscriberSummary.pppoe}</strong> PPPoE aktif
						<span aria-hidden="true">·</span>
						<strong>{data.subscriberSummary.hotspot}</strong> Hotspot aktif
					</div>
				</div>
				<div class="subscriber-summary-meta">
					<span class="chip">Total {data.subscriberSummary.total} sesi</span>
					{#if data.subscriberSummary.unreachableRouters > 0}
						<span class="status offline">
							{data.subscriberSummary.unreachableRouters} router tidak terjangkau
						</span>
					{/if}
					<span class="subscriber-summary-link">Lihat detail →</span>
				</div>
			</a>
		{/if}

		{#if data.taskSummary}
			<a class="subscriber-summary-bar" href={resolve('/tasks')}>
				<div class="subscriber-summary-main">
					<span class="subscriber-summary-eyebrow">Tugas NOC</span>
					<div class="subscriber-summary-counts">
						<strong>{data.taskSummary.active}</strong> tugas aktif
						<span aria-hidden="true">·</span>
						<strong>{data.taskSummary.done}</strong> selesai
					</div>
				</div>
				<div class="subscriber-summary-meta">
					{#if data.taskSummary.overdue > 0}
						<span class="status offline">{data.taskSummary.overdue} lewat tenggat</span>
					{:else}
						<span class="chip">On track</span>
					{/if}
					<span class="subscriber-summary-link">Buka board →</span>
				</div>
			</a>
		{/if}
	</div>
{/if}

<section class="card traffic-card">
	<div class="card-head">
		<div>
			<h2 class="card-title">Trafik jaringan</h2>
			<p class="card-subtitle">
				{#if selectedDeviceName}
					Throughput {selectedDeviceName}{data.iface
						? ` · interface ${data.iface}`
						: ' · semua interface'}.
				{:else}
					Total throughput yang terkumpul dari seluruh perangkat.
				{/if}
			</p>
		</div>
		<div class="range-tabs" aria-label="Rentang waktu grafik">
			{#each Object.entries(data.rangeLabels) as [key, label] (key)}
				<a
					class:active={data.range === key}
					href="{resolve('/')}?{rangeQuery(key)}"
					aria-current={data.range === key ? 'page' : undefined}
				>
					{label}
				</a>
			{/each}
		</div>
	</div>

	<form class="traffic-filters" method="GET" action={resolve('/')}>
		<input type="hidden" name="range" value={data.range} />
		<label>
			<span>Perangkat</span>
			<select
				name="device"
				value={data.device}
				onchange={(event) => {
					const form = event.currentTarget.form;
					const ifaceSelect = form?.elements.namedItem('iface') as HTMLSelectElement | null;
					if (ifaceSelect) ifaceSelect.value = '';
					form?.submit();
				}}
			>
				<option value={0}>Semua perangkat</option>
				{#each devices as device (device.id)}
					<option value={device.id}>{device.name}</option>
				{/each}
			</select>
		</label>
		<label>
			<span>Interface</span>
			<input
				type="search"
				class="iface-search"
				placeholder="Cari interface…"
				aria-label="Cari interface"
				bind:value={ifaceSearch}
			/>
			<select
				name="iface"
				disabled={data.device === 0}
				value={data.iface}
				onchange={(event) => event.currentTarget.form?.submit()}
			>
				<option value="">Semua interface</option>
				{#each filteredInterfaces as item (`${item.deviceId}-${item.name}`)}
					<option value={item.name}>{item.name}</option>
				{/each}
			</select>
		</label>
		<button class="btn small" type="submit">Terapkan</button>
	</form>

	<div class="traffic-summary">
		<div class="traffic-metric rx">
			<span class="legend-dot rx"></span>
			<span class="traffic-metric-label">Download</span>
			<strong>{formatBps(latestTraffic?.rxBps)}</strong>
		</div>
		<div class="traffic-metric tx">
			<span class="legend-dot tx"></span>
			<span class="traffic-metric-label">Upload</span>
			<strong>{formatBps(latestTraffic?.txBps)}</strong>
		</div>
		<div class="traffic-metric peak">
			<span class="traffic-metric-label">Puncak</span>
			<strong>{formatBps(peakTraffic)}</strong>
		</div>
	</div>

	<TrafficChart points={traffic} />
</section>

<section class="card">
	<div class="card-head">
		<div>
			<h2 class="card-title">Kesehatan latency & ping</h2>
			<p class="card-subtitle">
				Kualitas koneksi ke layanan publik, diukur langsung dari router MikroTik yang dipilih.
			</p>
		</div>
		{#if selectedGroup}
			<div class="health-summary">
				<label class="pon-select-label">
					<span>Perangkat</span>
					<select
						class="pon-select"
						aria-label="Pilih perangkat untuk kesehatan ping"
						value={selectedGroup.deviceId}
						onchange={(event) => (selectedDeviceId = Number(event.currentTarget.value))}
					>
						{#each pingGroups as group (group.deviceId)}
							<option value={group.deviceId}>
								{group.deviceName} · {group.deviceIp || `#${group.deviceId}`}
							</option>
						{/each}
					</select>
				</label>
				<span class="chip">{healthSummary.ok} target baik</span>
				{#if healthSummary.degraded > 0}
					<span class="status degraded">{healthSummary.degraded} degradasi</span>
				{/if}
				{#if healthSummary.down > 0}
					<span class="status offline">{healthSummary.down} gagal</span>
				{/if}
				{#if healthSummary.unknown > 0}
					<span class="chip">{healthSummary.unknown} tanpa data</span>
				{/if}
			</div>
		{/if}
	</div>

	{#if !selectedGroup}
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
					<path d="M5 12.5l4.5 4.5L19 7.5" stroke-linecap="round" stroke-linejoin="round" />
				</svg>
			</div>
			<h3>Belum ada pengukuran ping</h3>
			<p>
				Tambahkan perangkat MikroTik (koneksi API/HTTP). Worker akan mengukur DNS, YouTube, TikTok,
				WhatsApp, dan Facebook secara berkala.
			</p>
			<a class="btn primary" href={resolve('/devices/new')}>Tambah perangkat MikroTik</a>
		</div>
	{:else}
		<div class="health-grid">
			{#each selectedGroup.targets as target (target.targetKey)}
				<article class="health-card">
					<div class="health-card-head">
						<div>
							<h3>{target.targetName}</h3>
							<p class="mono">{target.targetHost}</p>
						</div>
						<span class="status {target.status}">{pingStatusLabel(target.status)}</span>
					</div>
					<div class="health-card-body">
						<div>
							<span class="health-label">Latency rata-rata</span>
							<strong>{formatLatency(target.avgLatencyMs)}</strong>
						</div>
						<div>
							<span class="health-label">Packet loss</span>
							<strong>{formatPercent(target.packetLoss)}</strong>
						</div>
					</div>
					<p class="health-foot">Diperiksa {formatDateTime(target.checkedAt)}</p>
				</article>
			{/each}
		</div>
	{/if}
</section>

<section class="card">
	<div class="card-head">
		<div>
			<h2 class="card-title">Perangkat terbaru</h2>
			<p class="card-subtitle">Perangkat yang terdaftar di sistem, diurutkan dari yang terbaru.</p>
		</div>
		<a class="link" href={resolve('/devices')}>Lihat semua perangkat →</a>
	</div>

	{#if devices.length === 0}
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
					<rect x="3" y="4" width="18" height="6" rx="2" />
					<rect x="3" y="14" width="18" height="6" rx="2" />
					<path d="M7 7h.01M7 17h.01" stroke-linecap="round" stroke-width="2.4" />
				</svg>
			</div>
			<h3>Belum ada perangkat</h3>
			<p>Mulai dari menu Perangkat untuk mendaftarkan router atau switch pertama.</p>
			<a class="btn primary" href={resolve('/devices/new')}>Tambah perangkat</a>
		</div>
	{:else}
		<div class="table-wrap">
			<table class="recent-table">
				<thead>
					<tr>
						<th>Perangkat</th>
						<th>Tipe</th>
						<th>Status</th>
						<th>Uptime / Downtime</th>
						<th>Ditambahkan</th>
						<th><span class="sr-only">Aksi</span></th>
					</tr>
				</thead>
				<tbody>
					{#each recentDevices as device (device.id)}
						<tr>
							<td>
								<div class="device-cell">
									<a class="device-name" href={resolve('/devices/[id]', { id: String(device.id) })}>
										{device.name}
									</a>
									<span class="device-ip">{device.ipAddress}</span>
								</div>
							</td>
							<td><span class="chip">{typeLabel(device.deviceType)}</span></td>
							<td><span class={`status ${device.status}`}>{statusLabel(device.status)}</span></td>
							<td class="mono">
								{#if device.status === 'online'}
									<div class="device-cell">
										<span style="color: var(--success, #15803d); font-weight: 600;">
											Up: {formatDurationSeconds(device.uptimeSeconds)}
										</span>
										{#if device.lastDowntimeSeconds !== null && device.lastDowntimeSeconds !== undefined}
											<span
												class="device-ip"
												title={device.lastOfflineAt ? formatDateTime(device.lastOfflineAt) : undefined}
											>
												Down lalu: {formatDurationSeconds(device.lastDowntimeSeconds)}{device.lastOfflineAt
													? ` (${formatShortDateTime(device.lastOfflineAt)})`
													: ''}
											</span>
										{/if}
									</div>
								{:else if device.status === 'offline'}
									<div class="device-cell">
										<span style="color: var(--danger, #dc2626); font-weight: 600;">
											Down: {formatDurationSeconds(device.downtimeSeconds)}
										</span>
										{#if device.statusChangedAt || device.lastOfflineAt}
											<span
												class="device-ip"
												title={formatDateTime(device.statusChangedAt ?? device.lastOfflineAt)}
											>
												Mulai: {formatShortDateTime(device.statusChangedAt ?? device.lastOfflineAt)} WIB
											</span>
										{/if}
									</div>
								{:else}
									—
								{/if}
							</td>
							<td class="mono">{formatDateTime(device.createdAt)}</td>
							<td>
								<div class="row-actions">
									<a class="link" href={resolve('/devices/[id]', { id: String(device.id) })}>
										Detail
									</a>
								</div>
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
		<TablePagination
			totalItems={sortedDevices.length}
			bind:page={devicePage}
			bind:pageSize={devicePageSize}
			pageSizeOptions={[5, 10, 25, 50]}
			itemLabel="perangkat"
		/>
	{/if}
</section>
