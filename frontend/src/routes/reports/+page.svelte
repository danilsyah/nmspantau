<script lang="ts">
	import { resolve } from '$app/paths';
	import '#lib/styles/reports.css';
	import ReportPrintDocument from '#lib/components/ReportPrintDocument.svelte';
	import ReportSlaModal from '#lib/components/ReportSlaModal.svelte';
	import ReportTrendChart from '#lib/components/ReportTrendChart.svelte';
	import StatGrid from '#lib/components/StatGrid.svelte';
	import {
		formatBps,
		formatDurationSeconds,
		formatLatency,
		formatPercent,
		formatShortDateTime
	} from '#lib/format';
	import {
		statusLabel,
		typeLabel,
		type ReportChartMetric,
		type ReportMode
	} from '#lib/types';
	import type { ActionData, PageData } from './$types';

	let { data, form }: { data: PageData; form: ActionData } = $props();

	let mode = $derived<ReportMode>(data.query.mode ?? 'monthly');
	let fromDate = $derived(data.query.from ?? data.report?.period.fromDate ?? '');
	let toDate = $derived(data.query.to ?? data.report?.period.toDate ?? '');
	let year = $derived(data.query.year ?? new Date().getFullYear());
	let month = $derived(data.query.month ?? new Date().getMonth() + 1);
	let deviceId = $derived(data.query.deviceId ? String(data.query.deviceId) : '');
	let interfaceName = $derived(data.query.interfaceName ?? '');
	let chartMetric = $state<ReportChartMetric>('incidents');
	let slaModalOpen = $state(false);

	const report = $derived(data.report);
	const deviceDowntimes = $derived(report?.deviceDowntimes ?? []);
	const totalDeviceDownSummary = $derived.by(() => {
		let downCount = 0;
		let downtimeSeconds = 0;
		for (const item of deviceDowntimes) {
			downCount += item.downCount;
			downtimeSeconds += item.downtimeSeconds;
		}
		return { downCount, downtimeSeconds };
	});
	const hasInternetPing = $derived(
		(report?.internet.totalPingChecks ?? 0) > 0 || (report?.internet.avgPacketLoss ?? null) !== null
	);
	const hasOpticalOnu = $derived((report?.subscribers.onuTotal ?? 0) > 0);
	const canManageDevices = $derived((data.permissions ?? []).includes('devices.manage'));
	const isCurrentInterfaceUplink = $derived.by(() => {
		const target = report?.interfaceName?.trim().toLowerCase();
		if (!target) return false;
		const list = report?.traffic.configuredUplinks ?? [];
		return list.some((u) => u.trim().toLowerCase() === target);
	});
	const deviceInterfaces = $derived(
		deviceId ? (data.interfacesByDevice?.[deviceId] ?? []) : []
	);
	const groupedInterfaces = $derived.by(() => {
		const physical: string[] = [];
		const vlan: string[] = [];
		const bridge: string[] = [];
		for (const name of deviceInterfaces) {
			const low = name.toLowerCase();
			if (low.startsWith('vlan')) vlan.push(name);
			else if (low.startsWith('bridge')) bridge.push(name);
			else physical.push(name);
		}
		return { physical, vlan, bridge };
	});
	const currentYear = new Date().getFullYear();
	const years = Array.from({ length: 5 }, (_, i) => currentYear - i);
	const months = [
		{ value: 1, label: 'Januari' },
		{ value: 2, label: 'Februari' },
		{ value: 3, label: 'Maret' },
		{ value: 4, label: 'April' },
		{ value: 5, label: 'Mei' },
		{ value: 6, label: 'Juni' },
		{ value: 7, label: 'Juli' },
		{ value: 8, label: 'Agustus' },
		{ value: 9, label: 'September' },
		{ value: 10, label: 'Oktober' },
		{ value: 11, label: 'November' },
		{ value: 12, label: 'Desember' }
	];

	function csvQueryString(): string {
		const parts: string[] = [`mode=${encodeURIComponent(mode)}`];
		if (mode === 'range') {
			if (fromDate) parts.push(`from=${encodeURIComponent(fromDate)}`);
			if (toDate) parts.push(`to=${encodeURIComponent(toDate)}`);
		} else if (mode === 'monthly') {
			parts.push(`year=${year}`, `month=${month}`);
		} else {
			parts.push(`year=${year}`);
		}
		if (deviceId) parts.push(`deviceId=${encodeURIComponent(deviceId)}`);
		if (deviceId && interfaceName) {
			parts.push(`interfaceName=${encodeURIComponent(interfaceName)}`);
		}
		return `?${parts.join('&')}`;
	}

	function pillarTone(score: number): 'good' | 'warn' | 'bad' {
		if (score >= 85) return 'good';
		if (score >= 65) return 'warn';
		return 'bad';
	}

	function gradeClass(grade: string): string {
		return `grade-${grade.toLowerCase()}`;
	}

	function printReport() {
		const prevTitle = document.title;
		if (report) {
			const cleanPeriod = report.period.label.replace(/[^a-zA-Z0-9]+/g, '-').replace(/^-|-$/g, '');
			const cleanBrand = data.appName.replace(/[^a-zA-Z0-9.]+/g, '-').replace(/^-|-$/g, '');
			document.title = `Laporan-NOC-${cleanBrand}-${cleanPeriod}`;
		}
		const restore = () => {
			document.title = prevTitle;
			window.removeEventListener('afterprint', restore);
		};
		window.addEventListener('afterprint', restore);
		window.print();
	}
</script>

<svelte:head>
	<title>Laporan NOC · {data.appName} NMS</title>
</svelte:head>

{#if report}
	<ReportPrintDocument
		{report}
		appName={data.appName}
		{chartMetric}
		printedBy={data.user?.name || 'Tim NOC'}
	/>
{/if}

<div class="report-screen-view">
<div class="page-header">
	<div>
		<p class="eyebrow">Monitoring · Laporan Eksekutif &amp; Operasional</p>
		<h1>Laporan NOC</h1>
		<p class="muted">
			Ringkasan kualitas jaringan internet, kondisi koneksi pelanggan, kestabilan koneksi, kapasitas
			trafik, dan rekap tugas NOC berdasarkan rentang tanggal, bulanan, atau tahunan.
		</p>
	</div>
	<div class="report-actions">
		<button class="btn ghost" type="button" onclick={() => (slaModalOpen = true)}>
			<svg
				width="15"
				height="15"
				viewBox="0 0 24 24"
				fill="none"
				stroke="currentColor"
				stroke-width="2"
				stroke-linecap="round"
				stroke-linejoin="round"
				aria-hidden="true"
			>
				<circle cx="12" cy="12" r="10" />
				<path d="M12 16v-4" />
				<path d="M12 8h.01" />
			</svg>
			Aturan SLA
		</button>
		<a class="btn ghost" href="{resolve('/api/reports/csv')}{csvQueryString()}" download>
			Export CSV
		</a>
		<button class="btn ghost" type="button" onclick={printReport}>Cetak / PDF</button>
		<form method="POST" action="?/sendSummary">
			<input type="hidden" name="mode" value={mode} />
			<input type="hidden" name="from" value={fromDate} />
			<input type="hidden" name="to" value={toDate} />
			<input type="hidden" name="year" value={year} />
			<input type="hidden" name="month" value={month} />
			<input type="hidden" name="deviceId" value={deviceId} />
			<input type="hidden" name="interfaceName" value={deviceId ? interfaceName : ''} />
			<button class="btn primary" type="submit">Kirim ke WA / Telegram</button>
		</form>
	</div>
</div>

{#if data.apiError}
	<div class="banner danger" role="alert">{data.apiError}</div>
{/if}
{#if form?.error}
	<div class="banner danger" role="alert">{form.error}</div>
{/if}
{#if form?.notice}
	<div class="banner success" role="status">{form.notice}</div>
{/if}

<form class="report-filter-bar" method="GET" action={resolve('/reports')}>
	<div class="report-filter-group">
		<span class="report-filter-label">Mode Periode</span>
		<div class="filter-tabs" role="group" aria-label="Pilih mode periode laporan">
			<button type="button" class:active={mode === 'range'} onclick={() => (mode = 'range')}>
				Rentang Tanggal
			</button>
			<button type="button" class:active={mode === 'monthly'} onclick={() => (mode = 'monthly')}>
				Bulanan
			</button>
			<button type="button" class:active={mode === 'yearly'} onclick={() => (mode = 'yearly')}>
				Tahunan
			</button>
		</div>
		<input type="hidden" name="mode" value={mode} />
	</div>

	{#if mode === 'range'}
		<div class="report-filter-group">
			<label for="rep-from">Dari Tanggal</label>
			<input id="rep-from" type="date" name="from" bind:value={fromDate} required />
		</div>
		<div class="report-filter-group">
			<label for="rep-to">Sampai Tanggal</label>
			<input id="rep-to" type="date" name="to" bind:value={toDate} required />
		</div>
	{:else if mode === 'monthly'}
		<div class="report-filter-group">
			<label for="rep-month">Bulan</label>
			<select id="rep-month" class="pon-select" name="month" bind:value={month}>
				{#each months as m (m.value)}
					<option value={m.value}>{m.label}</option>
				{/each}
			</select>
		</div>
		<div class="report-filter-group">
			<label for="rep-year">Tahun</label>
			<select id="rep-year" class="pon-select" name="year" bind:value={year}>
				{#each years as y (y)}
					<option value={y}>{y}</option>
				{/each}
			</select>
		</div>
	{:else}
		<div class="report-filter-group">
			<label for="rep-year-only">Tahun</label>
			<select id="rep-year-only" class="pon-select" name="year" bind:value={year}>
				{#each years as y (y)}
					<option value={y}>{y}</option>
				{/each}
			</select>
		</div>
	{/if}

	<div class="report-filter-group">
		<label for="rep-device">Perangkat</label>
		<select
			id="rep-device"
			class="pon-select"
			name="deviceId"
			bind:value={deviceId}
			onchange={() => {
				interfaceName = '';
			}}
		>
			<option value="">Semua perangkat</option>
			{#each data.devices as dev (dev.id)}
				<option value={String(dev.id)}>{dev.name}</option>
			{/each}
		</select>
	</div>

	<div class="report-filter-group">
		<label for="rep-iface">Interface (Fisik / VLAN / Bridge)</label>
		<select
			id="rep-iface"
			class="pon-select"
			name="interfaceName"
			bind:value={interfaceName}
			disabled={!deviceId || deviceInterfaces.length === 0}
		>
			{#if !deviceId}
				<option value="">Pilih perangkat dahulu</option>
			{:else if deviceInterfaces.length === 0}
				<option value="">Belum ada interface</option>
			{:else}
				<option value="">Semua interface (agregat)</option>
				{#if groupedInterfaces.physical.length > 0}
					<optgroup label="Port Fisik">
						{#each groupedInterfaces.physical as iface (iface)}
							<option value={iface}>{iface}</option>
						{/each}
					</optgroup>
				{/if}
				{#if groupedInterfaces.vlan.length > 0}
					<optgroup label="VLAN">
						{#each groupedInterfaces.vlan as iface (iface)}
							<option value={iface}>{iface}</option>
						{/each}
					</optgroup>
				{/if}
				{#if groupedInterfaces.bridge.length > 0}
					<optgroup label="Bridge">
						{#each groupedInterfaces.bridge as iface (iface)}
							<option value={iface}>{iface}</option>
						{/each}
					</optgroup>
				{/if}
			{/if}
		</select>
	</div>

	<button class="btn primary" type="submit">Tampilkan Laporan</button>
</form>

{#if report}
	<section class="health-hero" aria-label="Skor kesehatan jaringan">
		<div class="health-score-box">
			<div class={`health-grade-circle ${gradeClass(report.health.grade)}`}>
				{report.health.grade}
			</div>
			<div class="health-score-meta">
				<span class="health-score-eyebrow-row">
					<span class="health-score-eyebrow">Skor Kesehatan</span>
					<button
						type="button"
						class="health-sla-help no-print"
						title="Lihat aturan perhitungan SLA Standar ISP"
						aria-label="Lihat aturan perhitungan SLA Standar ISP"
						onclick={() => (slaModalOpen = true)}
					>
						?
					</button>
				</span>
				<span class="health-score-num">{report.health.score.toFixed(1)}<span>/100</span></span>
				<span class="health-score-label">{report.health.label} · {report.period.label}</span>
			</div>
		</div>

		<div class="health-breakdown">
			<div class="health-pillar">
				<div class="health-pillar-head">
					<span>Ketersediaan Perangkat</span>
					<strong>{report.health.breakdown.availability.toFixed(1)}</strong>
				</div>
				<div class="health-bar-track">
					<div
						class={`health-bar-fill ${pillarTone(report.health.breakdown.availability)}`}
						style={`width: ${report.health.breakdown.availability}%`}
					></div>
				</div>
				<span class="health-pillar-note">
					Uptime {formatPercent(report.internet.deviceUptimePct)}
				</span>
			</div>
			<div class="health-pillar">
				<div class="health-pillar-head">
					<span>Kualitas Internet</span>
					<strong>{hasInternetPing ? report.health.breakdown.internet.toFixed(1) : 'N/A'}</strong>
				</div>
				<div class="health-bar-track">
					<div
						class={`health-bar-fill ${hasInternetPing ? pillarTone(report.health.breakdown.internet) : ''}`}
						style={`width: ${hasInternetPing ? report.health.breakdown.internet : 0}%`}
					></div>
				</div>
				<span class="health-pillar-note">
					{#if hasInternetPing}
						Router: {report.internet.pingSources?.join(', ') || 'Aktif'}
					{:else}
						Tidak berlaku (bukan Router · bobot 0%)
					{/if}
				</span>
			</div>
			<div class="health-pillar">
				<div class="health-pillar-head">
					<span>Kestabilan Koneksi</span>
					<strong>{report.health.breakdown.stability.toFixed(1)}</strong>
				</div>
				<div class="health-bar-track">
					<div
						class={`health-bar-fill ${pillarTone(report.health.breakdown.stability)}`}
						style={`width: ${report.health.breakdown.stability}%`}
					></div>
				</div>
				<span class="health-pillar-note">
					Rata-rata {(report.stability.avgDailyFlapping ?? 0).toFixed(1)} flap · {(
						report.stability.avgDailyIntermittent ?? 0
					).toFixed(1)} inter/hari ({report.stability.populationBase ?? 0} koneksi)
				</span>
			</div>
			<div class="health-pillar">
				<div class="health-pillar-head">
					<span>Kesehatan Optik ONU</span>
					<strong>{hasOpticalOnu ? report.health.breakdown.optical.toFixed(1) : 'N/A'}</strong>
				</div>
				<div class="health-bar-track">
					<div
						class={`health-bar-fill ${hasOpticalOnu ? pillarTone(report.health.breakdown.optical) : ''}`}
						style={`width: ${hasOpticalOnu ? report.health.breakdown.optical : 0}%`}
					></div>
				</div>
				<span class="health-pillar-note">
					{#if hasOpticalOnu}
						{report.subscribers.onuOnline}/{report.subscribers.onuTotal} online · {report
							.subscribers.onuWeakSignal} lemah
					{:else}
						Tidak berlaku (bukan OLT · bobot 0%)
					{/if}
				</span>
			</div>
		</div>
	</section>

	<StatGrid
		label="Ringkasan KPI laporan NOC"
		items={[
			{
				label: 'Uptime Perangkat',
				value: formatPercent(report.internet.deviceUptimePct),
				hint: `${report.internet.totalSamples.toLocaleString('id-ID')} sampel polling`,
				tone:
					(report.internet.deviceUptimePct ?? 100) >= 99
						? 'success'
						: (report.internet.deviceUptimePct ?? 100) >= 95
							? 'warning'
							: 'danger'
			},
			{
				label: hasInternetPing ? 'Latency & Packet Loss' : 'Latency Polling Perangkat',
				value: formatLatency(report.internet.avgLatencyMs),
				hint: hasInternetPing
					? `Puncak ${formatLatency(report.internet.maxLatencyMs)} · Loss ${formatPercent(report.internet.avgPacketLoss)}`
					: `Puncak ${formatLatency(report.internet.maxLatencyMs)} · non-router`,
				tone: (report.internet.avgPacketLoss ?? 0) <= 1 ? 'primary' : 'warning'
			},
			{
				label: 'Puncak Pelanggan Aktif',
				value: report.subscribers.maxTotal,
				hint: `PPPoE max ${report.subscribers.maxPppoe} · Hotspot max ${report.subscribers.maxHotspot}`,
				tone: 'success'
			},
			{
				label: 'Insiden Putus',
				value: report.stability.offlineEvents,
				hint: `Rata-rata ${(report.stability.avgDailyFlapping ?? 0).toFixed(1)} flapping · ${(report.stability.avgDailyIntermittent ?? 0).toFixed(1)} intermittent/hari`,
				tone: (report.stability.avgDailyFlapping ?? 0) >= 5 ? 'danger' : 'warning'
			}
		]}
	/>

	<section class="card">
		<div class="card-head">
			<div>
				<h2 class="card-title">
					Tren {report.period.groupBy === 'month' ? 'Bulanan' : 'Harian'} ({report.period.label})
				</h2>
				<p class="card-subtitle">
					Bandingkan perkembangan insiden, jumlah pelanggan aktif, latency, dan trafik selama
					periode laporan.
				</p>
			</div>
			<div class="filter-tabs no-print" role="group" aria-label="Pilih metrik grafik">
				<button
					type="button"
					class:active={chartMetric === 'incidents'}
					onclick={() => (chartMetric = 'incidents')}
				>
					Insiden Putus
				</button>
				<button
					type="button"
					class:active={chartMetric === 'subscribers'}
					onclick={() => (chartMetric = 'subscribers')}
				>
					Pelanggan Aktif
				</button>
				<button
					type="button"
					class:active={chartMetric === 'latency'}
					onclick={() => (chartMetric = 'latency')}
				>
					Latency
				</button>
				<button
					type="button"
					class:active={chartMetric === 'traffic'}
					onclick={() => (chartMetric = 'traffic')}
				>
					Trafik
				</button>
			</div>
		</div>
		<ReportTrendChart series={report.series} metric={chartMetric} />
	</section>

	<div class="report-grid-2">
		<section class="card">
			<div class="card-head">
				<div>
					<h2 class="card-title">Kondisi Koneksi Pelanggan &amp; Optik</h2>
					<p class="card-subtitle">Ringkasan PPPoE, Hotspot, dan kesehatan ONU OLT.</p>
				</div>
			</div>
			<div class="report-kv-grid">
				<div class="report-kv">
					<span>PPPoE Aktif</span>
					<strong>{Math.round(report.subscribers.avgPppoe)} / {report.subscribers.maxPppoe}</strong>
					<small>Rata-rata harian / puncak sesi</small>
				</div>
				<div class="report-kv">
					<span>Hotspot Aktif</span>
					<strong>
						{Math.round(report.subscribers.avgHotspot)} / {report.subscribers.maxHotspot}
					</strong>
					<small>Rata-rata harian / puncak sesi</small>
				</div>
				<div class="report-kv">
					<span>ONU OLT Online</span>
					<strong>{report.subscribers.onuOnline} / {report.subscribers.onuTotal}</strong>
					<small>
						{report.subscribers.onuOnlinePct.toFixed(1)}% online · {report.subscribers.onuOffline}
						offline
					</small>
				</div>
				<div class="report-kv">
					<span>ONU Redaman Lemah</span>
					<strong>{report.subscribers.onuWeakSignal}</strong>
					<small>Redaman Rx di bawah -27 dBm</small>
				</div>
			</div>
		</section>

		<section class="card">
			<div class="card-head">
				<div>
					<h2 class="card-title">Trafik Kapasitas &amp; Rekap Tugas NOC</h2>
					<p class="card-subtitle">
						{#if report.traffic.sourceLabel}
							Sumber bandwidth: <strong>{report.traffic.sourceLabel}</strong> (tidak diakumulasi).
						{:else}
							Throughput uplink jaringan dan progres penyelesaian pekerjaan NOC.
						{/if}
					</p>
				</div>
				<div class="row-actions no-print">
					{#if report.deviceId > 0 && report.interfaceName && canManageDevices}
						{#if isCurrentInterfaceUplink}
							<span class="chip">✓ Uplink Aktif</span>
							<form method="POST" action="?/setUplink">
								<input type="hidden" name="deviceId" value={report.deviceId} />
								<input type="hidden" name="interfaceName" value={report.interfaceName} />
								<input type="hidden" name="uplinkAction" value="remove" />
								<button class="btn small ghost" type="submit">Hapus Uplink</button>
							</form>
						{:else}
							<form method="POST" action="?/setUplink">
								<input type="hidden" name="deviceId" value={report.deviceId} />
								<input type="hidden" name="interfaceName" value={report.interfaceName} />
								<input type="hidden" name="uplinkAction" value="add" />
								<button class="btn small ghost" type="submit">+ Tambah ke Uplink</button>
							</form>
						{/if}
					{/if}
					<a class="btn small ghost" href={resolve('/tasks')}>Buka Tugas NOC</a>
				</div>
			</div>
			<div class="report-kv-grid">
				<div class="report-kv">
					<span>Download (Rx)</span>
					<strong>{formatBps(report.traffic.avgRxBps)}</strong>
					<small>Puncak: {formatBps(report.traffic.maxRxBps)}</small>
				</div>
				<div class="report-kv">
					<span>Upload (Tx)</span>
					<strong>{formatBps(report.traffic.avgTxBps)}</strong>
					<small>Puncak: {formatBps(report.traffic.maxTxBps)}</small>
				</div>
				<div class="report-kv">
					<span>Tugas Selesai (Periode Ini)</span>
					<strong>{report.tasks.completedInPeriod}</strong>
					<small>{report.tasks.createdInPeriod} tugas dibuat pada periode ini</small>
				</div>
				<div class="report-kv">
					<span>Tugas Aktif Saat Ini</span>
					<strong>{report.tasks.activeNow}</strong>
					<small>{report.tasks.overdueNow} melewati tenggat waktu</small>
				</div>
			</div>
			{#if (report.traffic.uplinkBreakdown?.length ?? 0) > 1}
				<div class="uplink-breakdown">
					<span class="uplink-breakdown-title">
						Rincian per Uplink ({report.traffic.uplinkBreakdown?.length} jalur)
					</span>
					<div class="uplink-breakdown-list">
						{#each report.traffic.uplinkBreakdown ?? [] as item (`${item.deviceId}-${item.interfaceName}`)}
							<div class="uplink-breakdown-row">
								<span class="uplink-breakdown-name">
									<strong class="mono">{item.interfaceName}</strong>
									<small>{item.deviceName}</small>
								</span>
								<span class="uplink-breakdown-rates mono">
									↓ {formatBps(item.avgRxBps)}
									<small>(max {formatBps(item.maxRxBps)})</small>
									· ↑ {formatBps(item.avgTxBps)}
									<small>(max {formatBps(item.maxTxBps)})</small>
								</span>
							</div>
						{/each}
					</div>
				</div>
			{/if}
		</section>
	</div>

	<section class="card">
		<div class="card-head">
			<div>
				<h2 class="card-title">Rekap Downtime per Perangkat</h2>
				<p class="card-subtitle">
					Kejadian perangkat benar-benar mati/offline (gagal dijangkau ≥ 3× polling berturut-turut /
					±90 detik) selama periode {report.period.label}.
				</p>
			</div>
			<span class="chip">
				{totalDeviceDownSummary.downCount.toLocaleString('id-ID')}× down · total off {totalDeviceDownSummary.downtimeSeconds >
				0
					? formatDurationSeconds(totalDeviceDownSummary.downtimeSeconds)
					: '0d'}
			</span>
		</div>

		{#if deviceDowntimes.length === 0}
			<div class="empty">
				<h3>Belum ada data perangkat pada periode ini</h3>
				<p>Data ketersediaan perangkat akan terisi otomatis oleh collector.</p>
			</div>
		{:else}
			<div class="table-wrap">
				<table class="data-table">
					<thead>
						<tr>
							<th>Perangkat</th>
							<th>Tipe</th>
							<th>Status</th>
							<th>Uptime</th>
							<th>Jumlah Down</th>
							<th>Total Durasi Off</th>
							<th>Down Terakhir</th>
						</tr>
					</thead>
					<tbody>
						{#each deviceDowntimes as item (item.deviceId)}
							<tr>
								<td>
									<div class="onu-duration">
										<a
											class="device-name"
											href={resolve('/devices/[id]', { id: String(item.deviceId) })}
										>
											<strong>{item.deviceName}</strong>
										</a>
										<span class="onu-sub mono">{item.ipAddress}</span>
									</div>
								</td>
								<td><span class="chip">{typeLabel(item.deviceType)}</span></td>
								<td>
									<span class={`status ${item.currentStatus}`}>
										{statusLabel(item.currentStatus)}
									</span>
								</td>
								<td class="mono">{formatPercent(item.uptimePct)}</td>
								<td class="mono">
									{#if item.downCount > 0}
										<span class="status" class:offline={item.downCount >= 5} class:anomaly={item.downCount < 5}>
											{item.downCount.toLocaleString('id-ID')}×
										</span>
									{:else}
										<span class="status online">0×</span>
									{/if}
								</td>
								<td class="mono">
									{#if item.downtimeSeconds > 0}
										<strong>{formatDurationSeconds(item.downtimeSeconds)}</strong>
									{:else}
										<span class="muted">0d</span>
									{/if}
								</td>
								<td class="mono">
									{item.lastOfflineAt ? `${formatShortDateTime(item.lastOfflineAt)} WIB` : '—'}
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
	</section>

	<section class="card">
		<div class="card-head">
			<div>
				<h2 class="card-title">Kualitas Jaringan Internet per Target Ping</h2>
				<p class="card-subtitle">
					{#if (report.internet.pingSources?.length ?? 0) > 0}
						Sumber ping: Router <strong>{report.internet.pingSources?.join(', ')}</strong> ·
						penilaian SLA ketat berdasarkan packet loss &amp; latency.
					{:else}
						Rekap availability, latency rata-rata/puncak, dan packet loss dari perangkat Router.
					{/if}
				</p>
			</div>
			<span class="chip">{report.internet.totalPingChecks.toLocaleString('id-ID')} cek ping</span>
		</div>

		{#if report.internet.pingTargets.length === 0}
			<div class="empty">
				<h3>Belum ada data ping pada periode ini</h3>
				<p>Data ping target akan terisi otomatis setelah collector menjalankan uji ping.</p>
			</div>
		{:else}
			<div class="table-wrap">
				<table class="data-table">
					<thead>
						<tr>
							<th>Target Ping</th>
							<th>Host</th>
							<th>Uptime</th>
							<th>Latency Rata-rata</th>
							<th>Latency Puncak</th>
							<th>Packet Loss</th>
							<th>Total Cek</th>
						</tr>
					</thead>
					<tbody>
						{#each report.internet.pingTargets as target (target.targetKey)}
							<tr>
								<td><strong>{target.targetName || target.targetKey}</strong></td>
								<td class="mono">{target.targetHost || '—'}</td>
								<td class="mono">{target.uptimePct.toFixed(2)}%</td>
								<td class="mono">{formatLatency(target.avgLatencyMs)}</td>
								<td class="mono">{formatLatency(target.maxLatencyMs)}</td>
								<td class="mono">{formatPercent(target.avgPacketLoss)}</td>
								<td class="mono">{target.checkCount.toLocaleString('id-ID')}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
	</section>

	<section class="card">
		<div class="card-head">
			<div>
				<h2 class="card-title">Top 10 Pelanggan / ONU Paling Sering Bermasalah</h2>
				<p class="card-subtitle">
					Evaluasi per hari (24 jam WIB) selama {report.stability.activeDays ?? 1} hari aktif ·
					rata-rata <strong>{(report.stability.avgDailyFlapping ?? 0).toFixed(1)}</strong>
					flapping/hari &amp;
					<strong>{(report.stability.avgDailyIntermittent ?? 0).toFixed(1)}</strong>
					intermittent/hari dari {report.stability.populationBase ?? 0} koneksi aktif.
				</p>
			</div>
			<span class="chip">{report.stability.totalIncidents} total transisi</span>
		</div>

		{#if report.stability.topUnstable.length === 0}
			<div class="empty">
				<h3>Tidak ada subjek berulang bermasalah</h3>
				<p>Koneksi pelanggan dan ONU terpantau stabil pada periode {report.period.label}.</p>
			</div>
		{:else}
			<div class="table-wrap">
				<table class="data-table">
					<thead>
						<tr>
							<th>#</th>
							<th>Subjek &amp; Perangkat</th>
							<th>MAC Address</th>
							<th>Kategori</th>
							<th>Tingkat</th>
							<th>Transisi (Putus / Pulih)</th>
							<th>Kejadian Terakhir</th>
						</tr>
					</thead>
					<tbody>
						{#each report.stability.topUnstable as item, idx (`${item.deviceId}-${item.subjectKey}`)}
							<tr>
								<td class="mono">{idx + 1}</td>
								<td>
									<div class="onu-duration">
										<strong>{item.subjectName}</strong>
										<span class="onu-sub">{item.deviceName}</span>
									</div>
								</td>
								<td class="mono">{item.macAddress || '—'}</td>
								<td><span class="chip">{item.category.toUpperCase()}</span></td>
								<td>
									<span
										class="status"
										class:offline={item.severity === 'flapping'}
										class:anomaly={item.severity === 'intermittent'}
									>
										{item.severity === 'flapping' ? 'Flapping' : 'Intermittent'}
									</span>
								</td>
								<td class="mono">
									<strong>{item.transitions}x</strong> ({item.offlineCount} putus · {item.onlineCount}
									pulih{#if (item.peakDailyTransitions ?? 0) > 0}
										· puncak {item.peakDailyTransitions}x/hari
									{/if})
								</td>
								<td class="mono">{formatShortDateTime(item.lastEventAt)} WIB</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
	</section>
{/if}
</div>

<ReportSlaModal open={slaModalOpen} {report} onClose={() => (slaModalOpen = false)} />
