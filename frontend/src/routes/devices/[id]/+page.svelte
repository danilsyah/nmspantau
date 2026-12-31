<script lang="ts">
	import { resolve } from '$app/paths';
	import DeviceForm from '#lib/components/DeviceForm.svelte';
	import OltOnuTable from '#lib/components/OltOnuTable.svelte';
	import TablePagination from '#lib/components/TablePagination.svelte';
	import TrafficChart from '#lib/components/TrafficChart.svelte';
	import type { ActionData, PageData } from './$types';
	import {
		formatBps,
		formatDateTime,
		formatDurationSeconds,
		formatLatency,
		formatPercent,
		formatShortDateTime
	} from '#lib/format';
	import { connectionSummary, statusLabel, typeLabel } from '#lib/types';

	let { data, form }: { data: PageData; form: ActionData } = $props();

	const device = $derived(data.device);
	const latestMetric = $derived(data.latestMetric);
	const traffic = $derived(data.traffic);
	const latestTraffic = $derived(traffic.at(-1) ?? null);
	let ifaceSearch = $state('');
	const filteredInterfaces = $derived(
		data.interfaces.filter((item) =>
			item.name.toLowerCase().includes(ifaceSearch.trim().toLowerCase())
		)
	);

	function rangeQuery(range: string): string {
		const parts: string[] = [];
		if (range !== '1h') parts.push(`range=${encodeURIComponent(range)}`);
		if (data.iface) parts.push(`iface=${encodeURIComponent(data.iface)}`);
		return parts.join('&');
	}

	let pingPage = $state(1);
	let pingPageSize = $state(10);

	const recentPings = $derived.by(() => {
		const seen: Record<string, boolean> = {};
		const latest: typeof data.pingChecks = [];
		for (let i = data.pingChecks.length - 1; i >= 0; i--) {
			const check = data.pingChecks[i];
			if (!seen[check.targetKey]) {
				seen[check.targetKey] = true;
				latest.push(check);
			}
		}
		return latest;
	});
	const pingTotalPages = $derived(Math.max(1, Math.ceil(recentPings.length / pingPageSize)));
	const pingCurrentPage = $derived(Math.min(Math.max(1, pingPage), pingTotalPages));
	const paginatedPings = $derived(
		recentPings.slice((pingCurrentPage - 1) * pingPageSize, pingCurrentPage * pingPageSize)
	);
	const values = $derived(
		form?.values && Object.keys(form.values).length > 0
			? form.values
			: {
					name: device.name,
					deviceType: device.deviceType,
					connectionType: device.connectionType,
					ipAddress: device.ipAddress,
					snmpCommunity: device.snmpCommunity,
					snmpVersion: device.snmpVersion,
					snmpPort: device.snmpPort,
					mikrotikUsername: device.mikrotikUsername,
					mikrotikPort: device.mikrotikPort,
					mikrotikUseTls: device.mikrotikUseTls
				}
	);

	function confirmDelete(event: SubmitEvent) {
		if (!window.confirm(`Hapus perangkat "${device.name}"? Tindakan ini tidak bisa dibatalkan.`)) {
			event.preventDefault();
		}
	}
</script>

<svelte:head>
	<title>{device.name} · {data.appName} NMS</title>
</svelte:head>

<a class="back-link" href={resolve('/devices')}>
	<svg
		width="15"
		height="15"
		viewBox="0 0 24 24"
		fill="none"
		stroke="currentColor"
		stroke-width="2"
	>
		<path d="M15 18l-6-6 6-6" stroke-linecap="round" stroke-linejoin="round" />
	</svg>
	Kembali ke daftar perangkat
</a>

<div class="page-header">
	<div>
		<p class="eyebrow">Modul sistem · Perangkat</p>
		<div class="title-row">
			<h1>{device.name}</h1>
			<span class={`status ${device.status}`}>{statusLabel(device.status)}</span>
		</div>
		<p class="muted">Perbarui identitas dan kredensial koneksi perangkat ini.</p>
	</div>
</div>

{#if form?.error}
	<div class="banner danger" role="alert">{form.error}</div>
{/if}

<div class="detail-grid">
	<div class="card">
		<DeviceForm
			action="?/update"
			cancelHref={resolve('/devices')}
			{values}
			fields={form?.fields}
			submitLabel="Simpan perubahan"
			hasMikrotikPassword={device.hasMikrotikPassword}
			interfaceOptions={data.interfaces
				.map((i) => i.name)
				.filter((name) => !name.toLowerCase().startsWith('<pppoe-') && !name.toLowerCase().startsWith('pppoe-'))}
			testUrl={resolve('/api/devices/[id]/test-connection', { id: String(device.id) })}
		/>
	</div>

	<div>
		<div class="card meta-card">
			<h2>Detail perangkat</h2>
			<dl class="meta-list">
				<div class="meta-row">
					<dt>ID</dt>
					<dd>#{device.id}</dd>
				</div>
				<div class="meta-row">
					<dt>Alamat IP</dt>
					<dd class="mono">{device.ipAddress}</dd>
				</div>
				<div class="meta-row">
					<dt>Tipe</dt>
					<dd>{typeLabel(device.deviceType)}</dd>
				</div>
				<div class="meta-row">
					<dt>Koneksi</dt>
					<dd class="mono">{connectionSummary(device)}</dd>
				</div>
				{#if device.connectionType !== 'snmp'}
					<div class="meta-row">
						<dt>Username</dt>
						<dd class="mono">{device.mikrotikUsername}</dd>
					</div>
				{/if}
				<div class="meta-row">
					<dt>{device.status === 'offline' ? 'Downtime' : 'Uptime'}</dt>
					<dd class="mono">
						{#if device.status === 'online'}
							<span style="color: var(--success, #15803d); font-weight: 600;">
								{formatDurationSeconds(device.uptimeSeconds)}
							</span>
						{:else if device.status === 'offline'}
							<span style="color: var(--danger, #dc2626); font-weight: 600;">
								{formatDurationSeconds(device.downtimeSeconds)}
							</span>
							{#if device.statusChangedAt || device.lastOfflineAt}
								<span class="muted">
									(mulai {formatShortDateTime(device.statusChangedAt ?? device.lastOfflineAt)} WIB)
								</span>
							{/if}
						{:else}
							—
						{/if}
					</dd>
				</div>
				{#if device.lastDowntimeSeconds !== null && device.lastDowntimeSeconds !== undefined}
					<div class="meta-row">
						<dt>Downtime terakhir</dt>
						<dd class="mono">
							{formatDurationSeconds(device.lastDowntimeSeconds)}
							{#if device.lastOfflineAt}
								<span class="muted">({formatShortDateTime(device.lastOfflineAt)} WIB)</span>
							{/if}
						</dd>
					</div>
				{/if}
				<div class="meta-row">
					<dt>Terakhir terlihat</dt>
					<dd>{formatDateTime(device.lastSeenAt)}</dd>
				</div>
				<div class="meta-row">
					<dt>Ditambahkan</dt>
					<dd>{formatDateTime(device.createdAt)}</dd>
				</div>
				<div class="meta-row">
					<dt>Diperbarui</dt>
					<dd>{formatDateTime(device.updatedAt)}</dd>
				</div>
			</dl>
		</div>

		<div class="card meta-card" style="margin-top: 1rem;">
			<h2>Metrik terakhir</h2>
			{#if latestMetric}
				<dl class="meta-list">
					<div class="meta-row">
						<dt>Latensi</dt>
						<dd class="mono">{formatLatency(latestMetric.latencyMs)}</dd>
					</div>
					<div class="meta-row">
						<dt>CPU</dt>
						<dd class="mono">{formatPercent(latestMetric.cpuUsage)}</dd>
					</div>
					<div class="meta-row">
						<dt>Memori</dt>
						<dd class="mono">{formatPercent(latestMetric.memUsage)}</dd>
					</div>
					<div class="meta-row">
						<dt>Trafik RX / TX</dt>
						<dd class="mono">{formatBps(latestMetric.rxBps)} / {formatBps(latestMetric.txBps)}</dd>
					</div>
					<div class="meta-row">
						<dt>Packet loss</dt>
						<dd class="mono">{formatPercent(latestMetric.packetLoss)}</dd>
					</div>
					<div class="meta-row">
						<dt>Waktu sampling</dt>
						<dd>{formatDateTime(latestMetric.recordedAt)}</dd>
					</div>
				</dl>
			{:else}
				<p class="muted">Belum ada sampel metrik dari collector.</p>
			{/if}
		</div>

		<div class="card meta-card" style="margin-top: 1rem;">
			<div class="traffic-card-head">
				<h2>Trafik perangkat</h2>
				<div class="range-tabs" aria-label="Rentang waktu grafik perangkat">
					{#each Object.entries(data.rangeLabels) as [key, label] (key)}
						<a
							class:active={data.range === key}
							href="{resolve('/devices/[id]', { id: String(device.id) })}?{rangeQuery(key)}"
							aria-current={data.range === key ? 'page' : undefined}
						>
							{label}
						</a>
					{/each}
				</div>
			</div>
			<form
				class="traffic-filters compact"
				method="GET"
				action={resolve('/devices/[id]', { id: String(device.id) })}
			>
				<input type="hidden" name="range" value={data.range} />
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
						value={data.iface}
						onchange={(event) => event.currentTarget.form?.submit()}
					>
						<option value="">Semua interface</option>
						{#each filteredInterfaces as item (item.name)}
							<option value={item.name}>{item.name}</option>
						{/each}
					</select>
				</label>
				<button class="btn small" type="submit">Terapkan</button>
			</form>
			<div class="traffic-summary compact">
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
			</div>
			<TrafficChart points={traffic} />
		</div>

		{#if device.connectionType !== 'snmp'}
			<div class="card meta-card" style="margin-top: 1rem;">
				<h2>Kualitas ping per target</h2>
				{#if recentPings.length === 0}
					<p class="muted">Belum ada hasil ping. Worker akan mengisi tabel ini secara berkala.</p>
				{:else}
					<div class="table-wrap">
						<table class="ping-table">
							<thead>
								<tr>
									<th>Target</th>
									<th>Hasil</th>
									<th>Latency</th>
									<th>Loss</th>
								</tr>
							</thead>
							<tbody>
								{#each paginatedPings as check (check.id)}
									<tr>
										<td>
											<strong>{check.targetName}</strong>
											<span class="device-ip mono">{check.targetHost}</span>
										</td>
										<td>
											<span class={`status ${check.reachable ? 'online' : 'offline'}`}>
												{check.reachable ? 'Baik' : 'Gagal'}
											</span>
										</td>
										<td class="mono">{formatLatency(check.avgLatencyMs)}</td>
										<td class="mono">{formatPercent(check.packetLoss)}</td>
									</tr>
								{/each}
							</tbody>
						</table>
					</div>
					<TablePagination
						totalItems={recentPings.length}
						bind:page={pingPage}
						bind:pageSize={pingPageSize}
						pageSizeOptions={[5, 10, 25, 50]}
						itemLabel="target"
					/>
				{/if}
			</div>
		{/if}

		<div class="danger-zone">
			<h3>Hapus perangkat</h3>
			<p>Metrik dan riwayat alert perangkat ini ikut terhapus.</p>
			<form method="POST" action="?/delete" onsubmit={confirmDelete}>
				<button class="btn danger small" type="submit">Hapus perangkat</button>
			</form>
		</div>
	</div>
</div>

{#if device.deviceType === 'olt'}
	<div style="margin-top: 22px;">
		<OltOnuTable
			onus={data.onus}
			summary={data.onuSummary}
			syncAction="?/syncOnus"
			aliasAction="?/updateOnuAlias"
			notice={form?.onuNotice ?? null}
			error={form?.onuError ?? null}
		/>
	</div>
{/if}
