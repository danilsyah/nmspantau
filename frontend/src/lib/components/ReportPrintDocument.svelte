<script lang="ts">
	import '#lib/styles/report-print.css';
	import ReportTrendChart from '#lib/components/ReportTrendChart.svelte';
	import {
		formatBps,
		formatDateTime,
		formatDurationSeconds,
		formatLatency,
		formatPercent,
		formatShortDateTime
	} from '#lib/format';
	import { statusLabel, typeLabel, type NOCReport, type ReportChartMetric } from '#lib/types';

	interface Props {
		report: NOCReport;
		appName: string;
		chartMetric: ReportChartMetric;
		printedBy?: string;
	}

	let { report, appName, chartMetric, printedBy = 'Tim NOC' }: Props = $props();

	const brandDisplay = $derived(
		appName.trim().toUpperCase().endsWith('NMS') ? appName.trim() : `${appName.trim()} NMS`
	);

	const modeLabel = $derived(
		report.period.mode === 'yearly'
			? 'Laporan Tahunan'
			: report.period.mode === 'monthly'
				? 'Laporan Bulanan'
				: 'Laporan Rentang Tanggal'
	);

	const chartMetricLabel = $derived(
		chartMetric === 'incidents'
			? 'Insiden Putus'
			: chartMetric === 'subscribers'
				? 'Pelanggan Aktif (PPPoE & Hotspot)'
				: chartMetric === 'latency'
					? 'Latency & SLA Internet'
					: report.interfaceName
						? `Trafik Interface ${report.interfaceName}`
						: 'Trafik Kapasitas Jaringan'
	);

	function pillarTone(score: number): 'good' | 'warn' | 'bad' {
		if (score >= 85) return 'good';
		if (score >= 65) return 'warn';
		return 'bad';
	}

	function gradeClass(grade: string): string {
		return `grade-${grade.toLowerCase()}`;
	}

	function lossTone(loss: number | null): 'good' | 'warn' | 'bad' {
		if (loss === null) return 'good';
		if (loss <= 1) return 'good';
		if (loss <= 3) return 'warn';
		return 'bad';
	}

	const hasInternetPing = $derived(
		report.internet.totalPingChecks > 0 || report.internet.avgPacketLoss !== null
	);
	const hasOpticalOnu = $derived(report.subscribers.onuTotal > 0);
	const slaWeightSummary = $derived.by(() => {
		if (hasInternetPing && hasOpticalOnu) {
			return 'Ketersediaan 30% · Internet 30% · Kestabilan 25% · Optik ONU 15%';
		}
		if (hasInternetPing && !hasOpticalOnu) {
			return 'Ketersediaan 35% · Internet 35% · Kestabilan 30%';
		}
		if (!hasInternetPing && hasOpticalOnu) {
			return 'Ketersediaan 40% · Kestabilan 35% · Optik ONU 25%';
		}
		return 'Ketersediaan 55% · Kestabilan 45%';
	});

	const deviceDowntimes = $derived(report.deviceDowntimes ?? []);
	const totalDeviceDowntime = $derived.by(() => {
		let count = 0;
		let seconds = 0;
		for (const item of deviceDowntimes) {
			count += item.downCount;
			seconds += item.downtimeSeconds;
		}
		return { count, seconds };
	});

	const uptimeTone = $derived(
		(report.internet.deviceUptimePct ?? 100) >= 99
			? 'good'
			: (report.internet.deviceUptimePct ?? 100) >= 95
				? 'warn'
				: 'bad'
	);
</script>

<article class="report-print-doc" aria-label="Dokumen cetak laporan NOC">
	<header class="rpd-header">
		<div class="rpd-brand">
			<div class="rpd-logo" aria-hidden="true">
				<svg
					width="20"
					height="20"
					viewBox="0 0 24 24"
					fill="none"
					stroke="currentColor"
					stroke-width="2"
					stroke-linecap="round"
					stroke-linejoin="round"
				>
					<circle cx="12" cy="5" r="2.2" />
					<circle cx="6" cy="18" r="2.2" />
					<circle cx="18" cy="18" r="2.2" />
					<path d="M12 7.2V12m0 0-4.6 4.4M12 12l4.6 4.4" />
				</svg>
			</div>
			<div>
				<p class="rpd-eyebrow">Network Operations Center · {modeLabel}</p>
				<h1 class="rpd-title">Laporan Kualitas &amp; Operasional Jaringan</h1>
				<p class="rpd-subtitle">{appName} · Network Monitoring System</p>
			</div>
		</div>
		<div class="rpd-doc-meta">
			<div>Dicetak: <strong>{formatDateTime(report.generatedAt)}</strong></div>
			<div>Disusun oleh: <strong>{printedBy}</strong></div>
			<div>Status: <strong>Grade {report.health.grade} ({report.health.label})</strong></div>
		</div>
	</header>

	<section class="rpd-scope-bar" aria-label="Metadata cakupan laporan">
		<div class="rpd-scope-item">
			<span>Periode Laporan</span>
			<strong>{report.period.label}</strong>
			<small class="mono">{report.period.fromDate} s/d {report.period.toDate}</small>
		</div>
		<div class="rpd-scope-item">
			<span>Cakupan Perangkat</span>
			<strong>{report.deviceName || 'Semua Perangkat'}</strong>
			<small>
				{(report.internet.pingSources?.length ?? 0) > 0
					? `Ping Router: ${report.internet.pingSources?.join(', ')}`
					: 'Polling perangkat aktif'}
			</small>
		</div>
		<div class="rpd-scope-item">
			<span>Acuan Bandwidth</span>
			<strong>{report.interfaceName || report.traffic.sourceLabel || 'Uplink Utama'}</strong>
			<small>
				{report.interfaceName ? 'Interface dipilih manual' : 'Throughput berbasis uplink (non-akumulasi)'}
			</small>
		</div>
		<div class="rpd-scope-item">
			<span>Volume Sampel</span>
			<strong>{report.internet.totalSamples.toLocaleString('id-ID')} polling</strong>
			<small>
				{report.internet.totalPingChecks.toLocaleString('id-ID')} cek ping · {report.stability
					.activeDays ?? 1} hari aktif
			</small>
		</div>
	</section>

	<section class="rpd-section">
		<div class="rpd-sec-head">
			<h2 class="rpd-sec-title">1. Ringkasan Eksekutif &amp; Skor Kesehatan</h2>
			<p class="rpd-sec-note">Penilaian komposit 4 pilar operasional jaringan (skala 0–100)</p>
		</div>

		<div class="rpd-health-card">
			<div class="rpd-score-left">
				<div class={`rpd-grade ${gradeClass(report.health.grade)}`}>
					{report.health.grade}
				</div>
				<div class="rpd-score-meta">
					<span class="rpd-score-eyebrow">Skor Kesehatan</span>
					<span class="rpd-score-value">{report.health.score.toFixed(1)}<span>/100</span></span>
					<span class="rpd-score-status">{report.health.label}</span>
				</div>
			</div>

			<div class="rpd-pillars">
				<div class="rpd-pillar">
					<div class="rpd-pillar-top">
						<span>Ketersediaan Perangkat</span>
						<strong>{report.health.breakdown.availability.toFixed(1)}</strong>
					</div>
					<div class="rpd-bar-track">
						<div
							class={`rpd-bar-fill ${pillarTone(report.health.breakdown.availability)}`}
							style={`width: ${report.health.breakdown.availability}%`}
						></div>
					</div>
					<span class="rpd-pillar-note">
						Uptime {formatPercent(report.internet.deviceUptimePct)}
					</span>
				</div>

				<div class="rpd-pillar">
					<div class="rpd-pillar-top">
						<span>Kualitas Internet</span>
						<strong>{hasInternetPing ? report.health.breakdown.internet.toFixed(1) : 'N/A'}</strong>
					</div>
					<div class="rpd-bar-track">
						<div
							class={`rpd-bar-fill ${hasInternetPing ? pillarTone(report.health.breakdown.internet) : ''}`}
							style={`width: ${hasInternetPing ? report.health.breakdown.internet : 0}%`}
						></div>
					</div>
					<span class="rpd-pillar-note">
						{#if hasInternetPing}
							Router: {report.internet.pingSources?.join(', ') || 'Aktif'} · Loss {formatPercent(
								report.internet.avgPacketLoss
							)}
						{:else}
							Tidak berlaku (bukan Router · bobot 0%)
						{/if}
					</span>
				</div>

				<div class="rpd-pillar">
					<div class="rpd-pillar-top">
						<span>Kestabilan Koneksi</span>
						<strong>{report.health.breakdown.stability.toFixed(1)}</strong>
					</div>
					<div class="rpd-bar-track">
						<div
							class={`rpd-bar-fill ${pillarTone(report.health.breakdown.stability)}`}
							style={`width: ${report.health.breakdown.stability}%`}
						></div>
					</div>
					<span class="rpd-pillar-note">
						Rata-rata {(report.stability.avgDailyFlapping ?? 0).toFixed(1)} flap · {(
							report.stability.avgDailyIntermittent ?? 0
						).toFixed(1)} inter/hari ({report.stability.populationBase ?? 0} koneksi)
					</span>
				</div>

				<div class="rpd-pillar">
					<div class="rpd-pillar-top">
						<span>Kesehatan Optik ONU</span>
						<strong>{hasOpticalOnu ? report.health.breakdown.optical.toFixed(1) : 'N/A'}</strong>
					</div>
					<div class="rpd-bar-track">
						<div
							class={`rpd-bar-fill ${hasOpticalOnu ? pillarTone(report.health.breakdown.optical) : ''}`}
							style={`width: ${hasOpticalOnu ? report.health.breakdown.optical : 0}%`}
						></div>
					</div>
					<span class="rpd-pillar-note">
						{#if hasOpticalOnu}
							{report.subscribers.onuOnline}/{report.subscribers.onuTotal} online ({report.subscribers.onuOnlinePct.toFixed(
								1
							)}%) · {report.subscribers.onuWeakSignal} lemah
						{:else}
							Tidak berlaku (bukan OLT · bobot 0%)
						{/if}
					</span>
				</div>
			</div>
		</div>

		<div class="rpd-kpi-grid">
			<div class={`rpd-kpi ${uptimeTone}`}>
				<span>Uptime Perangkat</span>
				<strong class="mono">{formatPercent(report.internet.deviceUptimePct)}</strong>
				<small>{report.internet.totalSamples.toLocaleString('id-ID')} sampel polling</small>
			</div>
			<div class={`rpd-kpi ${lossTone(report.internet.avgPacketLoss)}`}>
				<span>Latency &amp; Loss</span>
				<strong class="mono">{formatLatency(report.internet.avgLatencyMs)}</strong>
				<small>
					Puncak {formatLatency(report.internet.maxLatencyMs)} · Loss {formatPercent(
						report.internet.avgPacketLoss
					)}
				</small>
			</div>
			<div class="rpd-kpi good">
				<span>Puncak Pelanggan</span>
				<strong class="mono">{report.subscribers.maxTotal.toLocaleString('id-ID')}</strong>
				<small>
					PPPoE max {report.subscribers.maxPppoe} · Hotspot max {report.subscribers.maxHotspot}
				</small>
			</div>
			<div class={`rpd-kpi ${(report.stability.avgDailyFlapping ?? 0) >= 5 ? 'bad' : 'warn'}`}>
				<span>Insiden Putus</span>
				<strong class="mono">{report.stability.offlineEvents.toLocaleString('id-ID')}</strong>
				<small>
					Rata-rata {(report.stability.avgDailyFlapping ?? 0).toFixed(1)} flap · {(
						report.stability.avgDailyIntermittent ?? 0
					).toFixed(1)} inter/hari
				</small>
			</div>
		</div>
	</section>

	<section class="rpd-section">
		<div class="rpd-sec-head">
			<h2 class="rpd-sec-title">2. Kondisi Pelanggan, Kapasitas Trafik &amp; Tugas NOC</h2>
			<p class="rpd-sec-note">Ringkasan layanan aktif, utilitas bandwidth, dan penyelesaian tugas</p>
		</div>

		<div class="rpd-two-col">
			<div class="rpd-panel">
				<div class="rpd-panel-head">
					<h3>Kondisi Pelanggan &amp; Optik OLT</h3>
					<p>Rata-rata harian, puncak sesi aktif, dan status ONU</p>
				</div>
				<div class="rpd-kv-grid">
					<div class="rpd-kv">
						<span>PPPoE Aktif</span>
						<strong class="mono">
							{Math.round(report.subscribers.avgPppoe)} / {report.subscribers.maxPppoe}
						</strong>
						<small>Rata-rata / puncak sesi</small>
					</div>
					<div class="rpd-kv">
						<span>Hotspot Aktif</span>
						<strong class="mono">
							{Math.round(report.subscribers.avgHotspot)} / {report.subscribers.maxHotspot}
						</strong>
						<small>Rata-rata / puncak sesi</small>
					</div>
					<div class="rpd-kv">
						<span>ONU OLT Online</span>
						<strong class="mono">
							{report.subscribers.onuOnline} / {report.subscribers.onuTotal}
						</strong>
						<small>
							{report.subscribers.onuOnlinePct.toFixed(1)}% online · {report.subscribers.onuOffline}
							offline
						</small>
					</div>
					<div class="rpd-kv">
						<span>Redaman Lemah</span>
						<strong class="mono">{report.subscribers.onuWeakSignal}</strong>
						<small>ONU dengan Rx &lt; -27 dBm</small>
					</div>
				</div>
			</div>

			<div class="rpd-panel">
				<div class="rpd-panel-head">
					<h3>Trafik Kapasitas &amp; Rekap Tugas NOC</h3>
					<p>
						{#if report.traffic.sourceLabel}
							Sumber: <strong>{report.traffic.sourceLabel}</strong>
						{:else}
							Throughput uplink &amp; progres pekerjaan NOC
						{/if}
					</p>
				</div>
				<div class="rpd-kv-grid">
					<div class="rpd-kv">
						<span>Download (Rx)</span>
						<strong class="mono">{formatBps(report.traffic.avgRxBps)}</strong>
						<small>Puncak: {formatBps(report.traffic.maxRxBps)}</small>
					</div>
					<div class="rpd-kv">
						<span>Upload (Tx)</span>
						<strong class="mono">{formatBps(report.traffic.avgTxBps)}</strong>
						<small>Puncak: {formatBps(report.traffic.maxTxBps)}</small>
					</div>
					<div class="rpd-kv">
						<span>Tugas Selesai</span>
						<strong class="mono">{report.tasks.completedInPeriod}</strong>
						<small>{report.tasks.createdInPeriod} tugas dibuat periode ini</small>
					</div>
					<div class="rpd-kv">
						<span>Tugas Aktif</span>
						<strong class="mono">{report.tasks.activeNow}</strong>
						<small>{report.tasks.overdueNow} melewati tenggat</small>
					</div>
				</div>
				{#if (report.traffic.uplinkBreakdown?.length ?? 0) > 1}
					<div class="rpd-uplink-breakdown">
						<div class="rpd-uplink-head">Rincian per Uplink</div>
						{#each report.traffic.uplinkBreakdown ?? [] as item (`${item.deviceId}-${item.interfaceName}`)}
							<div class="rpd-uplink-row">
								<span class="mono"><strong>{item.interfaceName}</strong> ({item.deviceName})</span>
								<span class="mono">
									↓ {formatBps(item.avgRxBps)} · ↑ {formatBps(item.avgTxBps)}
								</span>
							</div>
						{/each}
					</div>
				{/if}
			</div>
		</div>
	</section>

	{#if report.series.length > 0}
		<section class="rpd-section">
			<div class="rpd-sec-head">
				<h2 class="rpd-sec-title">
					3. Tren {report.period.groupBy === 'month' ? 'Bulanan' : 'Harian'} — {chartMetricLabel}
				</h2>
				<p class="rpd-sec-note">Periode {report.period.label}</p>
			</div>
			<div class="rpd-chart-frame">
				<ReportTrendChart series={report.series} metric={chartMetric} />
			</div>
		</section>
	{/if}

	<section class="rpd-section allow-break">
		<div class="rpd-sec-head">
			<h2 class="rpd-sec-title">4. Rekap Downtime per Perangkat</h2>
			<p class="rpd-sec-note">
				Down terkonfirmasi (≥ 3× gagal berturut / ±90d) · total {totalDeviceDowntime.count.toLocaleString(
					'id-ID'
				)}× down · off {totalDeviceDowntime.seconds > 0
					? formatDurationSeconds(totalDeviceDowntime.seconds)
					: '0d'}
			</p>
		</div>

		{#if deviceDowntimes.length === 0}
			<div class="rpd-empty">Belum ada data perangkat pada periode ini.</div>
		{:else}
			<table class="rpd-table">
				<colgroup>
					<col style="width: 26%" />
					<col style="width: 10%" />
					<col style="width: 11%" />
					<col style="width: 11%" />
					<col style="width: 12%" />
					<col style="width: 14%" />
					<col style="width: 16%" />
				</colgroup>
				<thead>
					<tr>
						<th>Perangkat</th>
						<th>Tipe</th>
						<th>Status</th>
						<th class="num">Uptime</th>
						<th class="num">Jumlah Down</th>
						<th class="num">Durasi Off</th>
						<th class="num">Down Terakhir</th>
					</tr>
				</thead>
				<tbody>
					{#each deviceDowntimes as item (item.deviceId)}
						<tr>
							<td>
								<span class="rpd-cell-main">{item.deviceName}</span>
								<span class="rpd-subtext mono">{item.ipAddress}</span>
							</td>
							<td><span class="rpd-pill neutral">{typeLabel(item.deviceType)}</span></td>
							<td>
								<span class={`rpd-pill ${item.currentStatus === 'online' ? 'good' : 'bad'}`}>
									{statusLabel(item.currentStatus)}
								</span>
							</td>
							<td class="num">{formatPercent(item.uptimePct)}</td>
							<td class="num">
								<span
									class={`rpd-pill ${item.downCount === 0 ? 'good' : item.downCount >= 5 ? 'bad' : 'warn'}`}
								>
									{item.downCount.toLocaleString('id-ID')}×
								</span>
							</td>
							<td class="num">
								<strong>
									{item.downtimeSeconds > 0 ? formatDurationSeconds(item.downtimeSeconds) : '0d'}
								</strong>
							</td>
							<td class="num">
								{item.lastOfflineAt ? `${formatShortDateTime(item.lastOfflineAt)} WIB` : '—'}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		{/if}
	</section>

	<section class="rpd-section allow-break">
		<div class="rpd-sec-head">
			<h2 class="rpd-sec-title">5. Kualitas Jaringan Internet per Target Ping</h2>
			<p class="rpd-sec-note">
				{(report.internet.pingSources?.length ?? 0) > 0
					? `Sumber Router: ${report.internet.pingSources?.join(', ')} · ${report.internet.totalPingChecks.toLocaleString('id-ID')} cek`
					: `${report.internet.totalPingChecks.toLocaleString('id-ID')} cek ping`}
			</p>
		</div>

		{#if report.internet.pingTargets.length === 0}
			<div class="rpd-empty">Belum ada data ping router pada periode ini.</div>
		{:else}
			<table class="rpd-table">
				<colgroup>
					<col style="width: 19%" />
					<col style="width: 22%" />
					<col style="width: 11%" />
					<col style="width: 13%" />
					<col style="width: 12%" />
					<col style="width: 12%" />
					<col style="width: 11%" />
				</colgroup>
				<thead>
					<tr>
						<th>Target Ping</th>
						<th>Host</th>
						<th class="num">Uptime</th>
						<th class="num">Avg Latency</th>
						<th class="num">Puncak</th>
						<th class="num">Packet Loss</th>
						<th class="num">Total Cek</th>
					</tr>
				</thead>
				<tbody>
					{#each report.internet.pingTargets as target (target.targetKey)}
						<tr>
							<td><strong>{target.targetName || target.targetKey}</strong></td>
							<td class="mono">{target.targetHost || '—'}</td>
							<td class="num">{target.uptimePct.toFixed(2)}%</td>
							<td class="num">{formatLatency(target.avgLatencyMs)}</td>
							<td class="num">{formatLatency(target.maxLatencyMs)}</td>
							<td class="num">
								<span class={`rpd-pill ${lossTone(target.avgPacketLoss)}`}>
									{formatPercent(target.avgPacketLoss)}
								</span>
							</td>
							<td class="num">{target.checkCount.toLocaleString('id-ID')}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		{/if}
	</section>

	<section class="rpd-section allow-break">
		<div class="rpd-sec-head">
			<h2 class="rpd-sec-title">6. Top 10 Subjek Paling Sering Bermasalah</h2>
			<p class="rpd-sec-note">
				Evaluasi harian ({report.stability.activeDays ?? 1} hari aktif) · total {report.stability
					.totalIncidents} transisi
			</p>
		</div>

		{#if report.stability.topUnstable.length === 0}
			<div class="rpd-empty">
				Tidak ada subjek berulang bermasalah pada periode {report.period.label}.
			</div>
		{:else}
			<table class="rpd-table">
				<colgroup>
					<col style="width: 4%" />
					<col style="width: 24%" />
					<col style="width: 18%" />
					<col style="width: 8%" />
					<col style="width: 10%" />
					<col style="width: 20%" />
					<col style="width: 16%" />
				</colgroup>
				<thead>
					<tr>
						<th>#</th>
						<th>Subjek &amp; Perangkat</th>
						<th>MAC Address</th>
						<th>Kategori</th>
						<th>Tingkat</th>
						<th>Frekuensi Transisi</th>
						<th class="num">Terakhir</th>
					</tr>
				</thead>
				<tbody>
					{#each report.stability.topUnstable as item, idx (`${item.deviceId}-${item.subjectKey}`)}
						<tr>
							<td class="rpd-idx">{idx + 1}</td>
							<td>
								<span class="rpd-cell-main">{item.subjectName}</span>
								<span class="rpd-subtext">{item.deviceName}</span>
							</td>
							<td class="mono" style="font-size: 8px; color: #334155;">
								{item.macAddress || '—'}
							</td>
							<td><span class="rpd-pill neutral">{item.category.toUpperCase()}</span></td>
							<td>
								<span class={`rpd-pill ${item.severity === 'flapping' ? 'bad' : 'warn'}`}>
									{item.severity === 'flapping' ? 'Flapping' : 'Intermittent'}
								</span>
							</td>
							<td>
								<span class="rpd-cell-main mono">
									{item.transitions}x
									{#if (item.peakDailyTransitions ?? 0) > 0}
										<span class="rpd-cell-peak">· puncak {item.peakDailyTransitions}x/hr</span>
									{/if}
								</span>
								<span class="rpd-subtext">
									{item.offlineCount} putus · {item.onlineCount} pulih
								</span>
							</td>
							<td class="num">{formatShortDateTime(item.lastEventAt)} WIB</td>
						</tr>
					{/each}
				</tbody>
			</table>
		{/if}
	</section>

	<div class="rpd-sla-footnote">
		<strong>Standar SLA ISP:</strong>
		Grade A (≥90 Sangat Baik) · B (80–89,9 Baik) · C (65–79,9 Perlu Perhatian) · D (&lt;65 Kritis)
		·
		<strong>Bobot:</strong>
		{slaWeightSummary}
	</div>

	<footer class="rpd-signoff">
		<div class="rpd-sign-grid">
			<div class="rpd-sign-box">
				<p class="rpd-sign-role">Disusun oleh</p>
				<div class="rpd-sign-space"></div>
				<p class="rpd-sign-name">{printedBy} · Tim NOC</p>
			</div>
			<div class="rpd-sign-box">
				<p class="rpd-sign-role">Diperiksa oleh</p>
				<div class="rpd-sign-space"></div>
				<p class="rpd-sign-name">Koordinator NOC</p>
			</div>
			<div class="rpd-sign-box">
				<p class="rpd-sign-role">Diketahui oleh</p>
				<div class="rpd-sign-space"></div>
				<p class="rpd-sign-name">Manajemen / Pimpinan</p>
			</div>
		</div>
		<div class="rpd-doc-foot">
			<span>{brandDisplay} · Laporan Resmi Kualitas Jaringan NOC</span>
			<span>Periode {report.period.label} · Dicetak {formatDateTime(report.generatedAt)}</span>
		</div>
	</footer>
</article>
