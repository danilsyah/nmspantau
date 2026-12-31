<script lang="ts">
	import { resolve } from '$app/paths';
	import type { ActionData, PageData } from './$types';
	import TablePagination from '#lib/components/TablePagination.svelte';
	import {
		formatBps,
		formatDateTime,
		formatDurationSeconds,
		formatLatency,
		formatShortDateTime
	} from '#lib/format';
	import { connectionSummary, statusLabel, typeLabel, type DeviceStatus } from '#lib/types';

	let { data, form }: { data: PageData; form: ActionData } = $props();

	let search = $state('');
	let statusFilter = $state<'all' | DeviceStatus>('all');
	let page = $state(1);
	let pageSize = $state(10);

	const devices = $derived(data.devices);
	const latestMetrics = $derived(data.latestMetrics);
	const filteredDevices = $derived.by(() => {
		const term = search.trim().toLowerCase();

		return devices.filter((device) => {
			const matchesStatus = statusFilter === 'all' || device.status === statusFilter;
			const matchesTerm =
				term === '' || device.name.toLowerCase().includes(term) || device.ipAddress.includes(term);

			return matchesStatus && matchesTerm;
		});
	});
	const totalPages = $derived(Math.max(1, Math.ceil(filteredDevices.length / pageSize)));
	const currentPage = $derived(Math.min(Math.max(1, page), totalPages));
	const paginatedDevices = $derived(
		filteredDevices.slice((currentPage - 1) * pageSize, currentPage * pageSize)
	);

	$effect(() => {
		void [search, statusFilter];
		page = 1;
	});

	const filterTabs: { value: 'all' | DeviceStatus; label: string }[] = [
		{ value: 'all', label: 'Semua' },
		{ value: 'online', label: 'Online' },
		{ value: 'offline', label: 'Offline' },
		{ value: 'unknown', label: 'Belum terpantau' }
	];

	function confirmDelete(event: SubmitEvent) {
		if (!window.confirm('Hapus perangkat ini? Data metrik historisnya juga akan terhapus.')) {
			event.preventDefault();
		}
	}
</script>

<svelte:head>
	<title>Perangkat · {data.appName} NMS</title>
</svelte:head>

<div class="page-header">
	<div>
		<p class="eyebrow">Modul sistem</p>
		<h1>Perangkat</h1>
		<p class="muted">Kelola inventaris router, switch, OLT, dan ONU yang dipantau.</p>
	</div>
	<a class="btn primary" href={resolve('/devices/new')}>
		<svg
			width="16"
			height="16"
			viewBox="0 0 24 24"
			fill="none"
			stroke="currentColor"
			stroke-width="2.2"
		>
			<path d="M12 5v14M5 12h14" stroke-linecap="round" />
		</svg>
		Tambah perangkat
	</a>
</div>

{#if data.notice}
	<div class="banner success" role="status">{data.notice}</div>
{/if}

{#if data.apiError}
	<div class="banner danger" role="alert">{data.apiError}</div>
{/if}

{#if form?.error}
	<div class="banner danger" role="alert">{form.error}</div>
{/if}

<section class="card">
	<div class="card-head">
		<div>
			<h2 class="card-title">Inventaris perangkat</h2>
			<p class="card-subtitle">Collector memantau status dan metrik perangkat secara berkala.</p>
		</div>
		<span class="chip">{filteredDevices.length} dari {devices.length} perangkat</span>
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
				placeholder="Cari nama atau alamat IP…"
				aria-label="Cari perangkat"
				bind:value={search}
			/>
		</label>

		<div class="filter-tabs" role="group" aria-label="Filter status">
			{#each filterTabs as tab (tab.value)}
				<button
					type="button"
					class:active={statusFilter === tab.value}
					aria-pressed={statusFilter === tab.value}
					onclick={() => (statusFilter = tab.value)}
				>
					{tab.label}
				</button>
			{/each}
		</div>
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
			<p>Tambahkan router atau switch pertama untuk mulai membangun inventaris.</p>
			<a class="btn primary" href={resolve('/devices/new')}>Tambah perangkat</a>
		</div>
	{:else if filteredDevices.length === 0}
		<div class="empty">
			<h3>Tidak ada perangkat yang cocok</h3>
			<p>Coba ubah kata kunci pencarian atau filter status.</p>
			<button
				class="btn ghost"
				type="button"
				onclick={() => {
					search = '';
					statusFilter = 'all';
				}}
			>
				Reset filter
			</button>
		</div>
	{:else}
		<div class="table-wrap">
			<table>
				<thead>
					<tr>
						<th>Perangkat</th>
						<th>Tipe</th>
						<th>Koneksi</th>
						<th>Status</th>
						<th>Uptime / Downtime</th>
						<th>Latensi / Trafik</th>
						<th>Terakhir terlihat</th>
						<th><span class="sr-only">Aksi</span></th>
					</tr>
				</thead>
				<tbody>
					{#each paginatedDevices as device (device.id)}
						{@const metric = latestMetrics[device.id]}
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
							<td class="mono">{connectionSummary(device)}</td>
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
												Down lalu: {formatDurationSeconds(device.lastDowntimeSeconds)}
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
							<td class="mono">
								{#if metric}
									{formatLatency(metric.latencyMs)} · ↓{formatBps(metric.rxBps)} / ↑{formatBps(
										metric.txBps
									)}
								{:else}
									—
								{/if}
							</td>
							<td class="mono">{formatDateTime(device.lastSeenAt)}</td>
							<td>
								<div class="row-actions">
									<a class="link" href={resolve('/devices/[id]', { id: String(device.id) })}>
										Edit
									</a>
									<form method="POST" action="?/delete" onsubmit={confirmDelete}>
										<input type="hidden" name="id" value={device.id} />
										<button class="link danger" type="submit">Hapus</button>
									</form>
								</div>
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
		<TablePagination
			totalItems={filteredDevices.length}
			bind:page
			bind:pageSize
			itemLabel="perangkat"
		/>
	{/if}
</section>
