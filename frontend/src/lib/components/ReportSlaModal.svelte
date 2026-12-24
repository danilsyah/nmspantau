<script lang="ts">
	import { formatLatency, formatPercent } from '#lib/format';
	import type { NOCReport } from '#lib/types';

	interface Props {
		open: boolean;
		report: NOCReport | null;
		onClose: () => void;
	}

	let { open, report, onClose }: Props = $props();

	const hasInternet = $derived(
		(report?.internet.totalPingChecks ?? 0) > 0 || report?.internet.avgPacketLoss !== null
	);
	const hasOptical = $derived((report?.subscribers.onuTotal ?? 0) > 0);

	const weights = $derived.by(() => {
		if (hasInternet && hasOptical) {
			return { availability: 30, internet: 30, stability: 25, optical: 15 };
		}
		if (hasInternet && !hasOptical) {
			return { availability: 35, internet: 35, stability: 30, optical: 0 };
		}
		if (!hasInternet && hasOptical) {
			return { availability: 40, internet: 0, stability: 35, optical: 25 };
		}
		return { availability: 55, internet: 0, stability: 45, optical: 0 };
	});

	const weightModeLabel = $derived.by(() => {
		if (hasInternet && hasOptical) return 'Aktif (Global/Full): 30 / 30 / 25 / 15%';
		if (hasInternet && !hasOptical) return 'Aktif (Router, tanpa OLT): 35 / 35 / 30%';
		if (!hasInternet && hasOptical) return 'Aktif (OLT, tanpa ping router): 40 / 35 / 25%';
		return 'Aktif (Switch/Non-Router): 55 / 45%';
	});

	const liveRows = $derived.by(() => {
		if (!report) return [];
		const b = report.health.breakdown;
		const rows = [
			{
				name: 'Ketersediaan Perangkat',
				score: b.availability,
				weight: weights.availability,
				points: (b.availability * weights.availability) / 100,
				detail: `Uptime ${formatPercent(report.internet.deviceUptimePct)}`
			}
		];
		if (hasInternet) {
			rows.push({
				name: 'Kualitas Internet (SLA Ketat)',
				score: b.internet,
				weight: weights.internet,
				points: (b.internet * weights.internet) / 100,
				detail: `Loss ${formatPercent(report.internet.avgPacketLoss)} · Latency ${formatLatency(report.internet.avgLatencyMs)}`
			});
		}
		rows.push({
			name: 'Kestabilan Koneksi',
			score: b.stability,
			weight: weights.stability,
			points: (b.stability * weights.stability) / 100,
			detail: `${(report.stability.avgDailyFlapping ?? 0).toFixed(1)} flap · ${(report.stability.avgDailyIntermittent ?? 0).toFixed(1)} inter/hr (${report.stability.populationBase ?? 0} koneksi)`
		});
		if (hasOptical) {
			rows.push({
				name: 'Kesehatan Optik ONU',
				score: b.optical,
				weight: weights.optical,
				points: (b.optical * weights.optical) / 100,
				detail: `${report.subscribers.onuOnline}/${report.subscribers.onuTotal} online · ${report.subscribers.onuWeakSignal} lemah`
			});
		}
		return rows;
	});

	const grades = [
		{ grade: 'A', range: '90 – 100', label: 'Sangat Baik', tone: 'grade-a', desc: 'Memenuhi SLA prima ISP' },
		{ grade: 'B', range: '80 – 89,9', label: 'Baik', tone: 'grade-b', desc: 'Operasional stabil & sehat' },
		{ grade: 'C', range: '65 – 79,9', label: 'Perlu Perhatian', tone: 'grade-c', desc: 'Ada degradasi, perlu tindakan' },
		{ grade: 'D', range: '< 65', label: 'Kritis', tone: 'grade-d', desc: 'Gangguan berat / melanggar SLA' }
	];

	function handleKeydown(event: KeyboardEvent) {
		if (open && event.key === 'Escape') {
			onClose();
		}
	}

	function handleBackdropClick(event: MouseEvent) {
		if (event.target === event.currentTarget) {
			onClose();
		}
	}
</script>

<svelte:window onkeydown={handleKeydown} />

{#if open}
	<!-- svelte-ignore a11y_click_events_have_key_events -->
	<div
		class="sla-modal-backdrop no-print"
		role="dialog"
		aria-modal="true"
		aria-labelledby="sla-modal-title"
		tabindex="-1"
		onclick={handleBackdropClick}
	>
		<div class="sla-modal">
			<div class="sla-modal-head">
				<div class="sla-modal-title-group">
					<span class="sla-modal-icon" aria-hidden="true">
						<svg
							width="18"
							height="18"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
							stroke-linecap="round"
							stroke-linejoin="round"
						>
							<circle cx="12" cy="12" r="10" />
							<path d="M12 16v-4" />
							<path d="M12 8h.01" />
						</svg>
					</span>
					<div>
						<h2 id="sla-modal-title">Aturan Perhitungan SLA Standar ISP</h2>
						<p class="sla-modal-subtitle">
							Panduan bobot skor kesehatan jaringan, rumus penalti 4 pilar, dan metode pengukuran
							uplink Laporan NOC.
						</p>
					</div>
				</div>
				<button
					type="button"
					class="sla-modal-close"
					aria-label="Tutup panduan SLA"
					onclick={onClose}
				>
					<svg
						width="18"
						height="18"
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="2"
						stroke-linecap="round"
					>
						<path d="M18 6L6 18M6 6l12 12" />
					</svg>
				</button>
			</div>

			<div class="sla-modal-body">
				{#if report}
					<section class="sla-live-card" aria-label="Rincian live perhitungan laporan aktif">
						<div class="sla-live-head">
							<div>
								<span class="sla-sec-eyebrow">Rincian Live · {report.period.label}</span>
								<p class="sla-live-scope">
									{report.deviceName || 'Semua Perangkat'}
									{#if report.interfaceName}
										· {report.interfaceName}
									{/if}
								</p>
							</div>
							<div class="sla-live-total">
								<span class={`sla-grade-pill grade-${report.health.grade.toLowerCase()}`}>
									Grade {report.health.grade} · {report.health.label}
								</span>
								<strong class="mono">{report.health.score.toFixed(1)}<span>/100</span></strong>
							</div>
						</div>

						<div class="sla-live-table">
							{#each liveRows as row (row.name)}
								<div class="sla-live-row">
									<div class="sla-live-name">
										<strong>{row.name}</strong>
										<small>{row.detail}</small>
									</div>
									<div class="sla-live-calc mono">
										<span>{row.score.toFixed(1)} × {row.weight}%</span>
										<strong>= {row.points.toFixed(1)} poin</strong>
									</div>
								</div>
							{/each}
						</div>
					</section>
				{/if}

				<section class="sla-section">
					<h3 class="sla-sec-title">1. Klasifikasi Grade Kesehatan</h3>
					<div class="sla-grade-grid">
						{#each grades as g (g.grade)}
							<div
								class={`sla-grade-card ${g.tone}`}
								class:current={report?.health.grade === g.grade}
							>
								<div class="sla-grade-top">
									<span class="sla-grade-letter">{g.grade}</span>
									<span class="sla-grade-range mono">{g.range}</span>
								</div>
								<strong>{g.label}</strong>
								<small>{g.desc}</small>
							</div>
						{/each}
					</div>
				</section>

				<section class="sla-section">
					<h3 class="sla-sec-title">
						2. Bobot &amp; Rumus 4 Pilar Penilaian
						<span class="sla-weight-note">({weightModeLabel})</span>
					</h3>

					<div class="sla-pillar-list">
						<article class="sla-rule-card">
							<div class="sla-rule-head">
								<strong>A. Ketersediaan Perangkat (Availability)</strong>
								<span class="chip">Bobot 30% (35% non-OLT)</span>
							</div>
							<p class="sla-rule-formula mono">Skor = 100 − (100 − Uptime%) × 5</p>
							<p class="sla-rule-desc">
								Dihitung dari rasio polling perangkat yang berhasil dijangkau collector
								(<code>daily_device_rollups</code>). Uptime <strong>99%</strong> = skor 95,
								<strong>95%</strong> = skor 75, dan <strong>≤ 80%</strong> = 0.
							</p>
						</article>

						<article class="sla-rule-card">
							<div class="sla-rule-head">
								<strong>B. Kualitas Internet (Kurva Ketat SLA ISP)</strong>
								<span class="chip">Bobot 30% (35% non-OLT)</span>
							</div>
							<p class="sla-rule-formula mono">
								Skor = 100 − (Packet Loss% × 12) − max(0, Latency − 30 ms) × 0,25
							</p>
							<p class="sla-rule-desc">
								Diambil khusus dari uji ping eksternal perangkat bertipe <strong>Router</strong>
								(6 target DNS/aplikasi; Switch &amp; OLT dikecualikan agar tidak bias DNS). Setiap
								<strong>1% packet loss</strong> memotong 12 poin (loss ≥ 8,3% = 0), dan setiap
								<strong>+10 ms</strong> di atas 30 ms memotong 2,5 poin.
							</p>
						</article>

						<article class="sla-rule-card">
							<div class="sla-rule-head">
								<strong>C. Kestabilan Koneksi (Evaluasi Harian &amp; Populasi)</strong>
								<span class="chip">Bobot 25% (30% non-OLT)</span>
							</div>
							<p class="sla-rule-formula mono">
								Skor = 100 − ((UnitHarianEfektif / PopulasiAktif) × 100) × 6,5
							</p>
							<p class="sla-rule-desc">
								Dievaluasi <strong>per hari (24 jam WIB)</strong> agar tidak terakumulasi antar
								tanggal: <strong>Flapping</strong> (≥ 6 transisi/hari, bobot 2×) dan
								<strong>Intermittent</strong> (3–5 transisi/hari, bobot 1×). Gangguan pada
								<strong>interface fisik (uplink/trunk)</strong> diberi bobot
								<strong>3× lebih berat</strong> dibanding koneksi pelanggan individual (PPPoE/ONU),
								lalu dinormalisasi terhadap populasi aktif (<code>Avg PPPoE + Total ONU</code>).
							</p>
						</article>

						<article class="sla-rule-card">
							<div class="sla-rule-head">
								<strong>D. Kesehatan Optik ONU OLT</strong>
								<span class="chip">Bobot 15% (khusus ada OLT)</span>
							</div>
							<p class="sla-rule-formula mono">
								Skor = 100 − (%ONU Offline × 1,5) − (%ONU Redaman &lt; −27 dBm × 1,0)
							</p>
							<p class="sla-rule-desc">
								Mengukur kesehatan jaringan akses FTTH dari snapshot OLT: persentase ONU yang sedang
								offline (penalti 1,5×) dan ONU dengan sinyal optik Rx lemah di bawah
								<strong>−27 dBm</strong> (penalti 1,0×).
							</p>
						</article>
					</div>
				</section>

				<section class="sla-section">
					<h3 class="sla-sec-title">3. Aturan Pengukuran Throughput Bandwidth (Multi-Uplink)</h3>
					<div class="sla-info-box">
						<p>
							Throughput <strong>Download (Rx)</strong> dan <strong>Upload (Tx)</strong> dihitung
							hanya dari <strong>interface uplink</strong> yang dikonfigurasi pada Router/perangkat
							(mendukung lebih dari 1 jalur ISP/IX per perangkat), atau deteksi otomatis 1 uplink
							Router jika belum diatur. Trafik dari port distribusi, Switch, dan OLT tidak
							diakumulasi ganda sehingga angka bandwidth mencerminkan kapasitas internet nyata.
						</p>
					</div>
				</section>
			</div>

			<div class="sla-modal-foot">
				<span class="sla-foot-note">
					Skor dibatasi pada rentang 0–100 dan diperbarui otomatis mengikuti periode &amp; cakupan
					laporan.
				</span>
				<button type="button" class="btn primary" onclick={onClose}>Mengerti</button>
			</div>
		</div>
	</div>
{/if}

<style>
	.sla-modal-backdrop {
		position: fixed;
		inset: 0;
		z-index: 70;
		display: grid;
		place-items: center;
		padding: 20px 16px;
		background: rgba(15, 23, 42, 0.56);
		backdrop-filter: blur(3px);
	}

	.sla-modal {
		display: flex;
		flex-direction: column;
		width: min(100%, 760px);
		max-height: 90dvh;
		overflow: hidden;
		border: 1px solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--surface);
		box-shadow: 0 28px 64px -22px rgba(15, 23, 42, 0.48);
	}

	.sla-modal-head {
		flex: 0 0 auto;
		display: flex;
		align-items: flex-start;
		justify-content: space-between;
		gap: 14px;
		padding: 18px 24px;
		border-bottom: 1px solid var(--border);
		background: var(--surface);
	}

	.sla-modal-title-group {
		display: flex;
		align-items: flex-start;
		gap: 12px;
	}

	.sla-modal-icon {
		flex: 0 0 auto;
		display: grid;
		place-items: center;
		width: 38px;
		height: 38px;
		border-radius: 11px;
		background: var(--primary-soft);
		color: var(--primary);
	}

	.sla-modal-head h2 {
		margin: 0;
		font-size: 17px;
		font-weight: 700;
		color: var(--text);
		line-height: 1.3;
	}

	.sla-modal-subtitle {
		margin: 2px 0 0;
		font-size: 12.5px;
		color: var(--muted);
		line-height: 1.4;
	}

	.sla-modal-close {
		flex: 0 0 auto;
		display: grid;
		place-items: center;
		width: 34px;
		height: 34px;
		padding: 0;
		border: 1px solid var(--border);
		border-radius: 10px;
		background: var(--surface);
		color: var(--muted);
		cursor: pointer;
	}

	.sla-modal-close:hover {
		background: var(--surface-muted);
		color: var(--text);
	}

	.sla-modal-body {
		flex: 1 1 auto;
		min-height: 0;
		overflow-y: auto;
		overscroll-behavior: contain;
		display: flex;
		flex-direction: column;
		gap: 18px;
		padding: 20px 24px;
	}

	.sla-live-card {
		padding: 14px 16px;
		border: 1px solid #bfdbfe;
		border-radius: var(--radius-md);
		background: linear-gradient(180deg, #f8fbff 0%, #ffffff 100%);
	}

	.sla-live-head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 10px;
		padding-bottom: 10px;
		border-bottom: 1px solid #e2e8f0;
	}

	.sla-sec-eyebrow {
		display: block;
		font-size: 10.5px;
		font-weight: 700;
		letter-spacing: 0.08em;
		text-transform: uppercase;
		color: var(--primary);
	}

	.sla-live-scope {
		margin: 2px 0 0;
		font-size: 13px;
		font-weight: 600;
		color: var(--text);
	}

	.sla-live-total {
		display: flex;
		align-items: center;
		gap: 10px;
	}

	.sla-live-total strong {
		font-size: 20px;
		font-weight: 800;
		color: var(--text);
	}

	.sla-live-total strong span {
		font-size: 12px;
		font-weight: 600;
		color: var(--muted);
	}

	.sla-grade-pill {
		padding: 3px 9px;
		border-radius: 999px;
		font-size: 11.5px;
		font-weight: 700;
	}

	.sla-grade-pill.grade-a {
		background: var(--success-soft);
		color: var(--success);
	}

	.sla-grade-pill.grade-b {
		background: var(--primary-soft);
		color: var(--primary-strong);
	}

	.sla-grade-pill.grade-c {
		background: var(--warning-soft);
		color: var(--warning);
	}

	.sla-grade-pill.grade-d {
		background: var(--danger-soft);
		color: var(--danger);
	}

	.sla-live-table {
		display: flex;
		flex-direction: column;
		gap: 8px;
		margin-top: 10px;
	}

	.sla-live-row {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		justify-content: space-between;
		gap: 6px 14px;
		font-size: 12.5px;
	}

	.sla-live-name strong {
		display: block;
		font-size: 12.5px;
		color: var(--text);
	}

	.sla-live-name small {
		display: block;
		font-size: 11px;
		color: var(--muted);
	}

	.sla-live-calc {
		display: inline-flex;
		align-items: baseline;
		gap: 8px;
		font-size: 12px;
		color: var(--muted);
	}

	.sla-live-calc strong {
		color: var(--text);
	}

	.sla-section {
		display: flex;
		flex-direction: column;
		gap: 10px;
	}

	.sla-sec-title {
		margin: 0;
		font-size: 13px;
		font-weight: 700;
		color: var(--text);
	}

	.sla-weight-note {
		font-weight: 500;
		font-size: 12px;
		color: var(--muted);
	}

	.sla-grade-grid {
		display: grid;
		grid-template-columns: repeat(4, minmax(0, 1fr));
		gap: 10px;
	}

	.sla-grade-card {
		padding: 10px 12px;
		border: 1px solid var(--border);
		border-radius: 11px;
		background: var(--surface-muted);
	}

	.sla-grade-card.current {
		box-shadow: 0 0 0 2px var(--primary);
		background: var(--surface);
	}

	.sla-grade-top {
		display: flex;
		align-items: center;
		justify-content: space-between;
		margin-bottom: 4px;
	}

	.sla-grade-letter {
		display: inline-grid;
		place-items: center;
		width: 24px;
		height: 24px;
		border-radius: 7px;
		font-size: 13px;
		font-weight: 800;
	}

	.sla-grade-card.grade-a .sla-grade-letter {
		background: var(--success-soft);
		color: var(--success);
	}

	.sla-grade-card.grade-b .sla-grade-letter {
		background: var(--primary-soft);
		color: var(--primary-strong);
	}

	.sla-grade-card.grade-c .sla-grade-letter {
		background: var(--warning-soft);
		color: var(--warning);
	}

	.sla-grade-card.grade-d .sla-grade-letter {
		background: var(--danger-soft);
		color: var(--danger);
	}

	.sla-grade-range {
		font-size: 11px;
		font-weight: 700;
		color: var(--muted);
	}

	.sla-grade-card strong {
		display: block;
		font-size: 12.5px;
		color: var(--text);
	}

	.sla-grade-card small {
		display: block;
		margin-top: 2px;
		font-size: 11px;
		color: var(--muted);
		line-height: 1.35;
	}

	.sla-pillar-list {
		display: flex;
		flex-direction: column;
		gap: 10px;
	}

	.sla-rule-card {
		padding: 12px 14px;
		border: 1px solid var(--border);
		border-radius: 12px;
		background: var(--surface);
	}

	.sla-rule-head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
		margin-bottom: 6px;
		font-size: 13px;
	}

	.sla-rule-formula {
		margin: 0 0 6px;
		padding: 6px 10px;
		border-radius: 8px;
		background: var(--surface-muted);
		border: 1px solid var(--border);
		font-size: 12px;
		font-weight: 600;
		color: var(--primary-strong);
	}

	.sla-rule-desc {
		margin: 0;
		font-size: 12.5px;
		line-height: 1.5;
		color: var(--muted);
	}

	.sla-rule-desc code {
		font-family: var(--font-mono);
		font-size: 11.5px;
		padding: 1px 5px;
		border-radius: 5px;
		background: var(--surface-muted);
		color: var(--text);
	}

	.sla-info-box {
		padding: 12px 14px;
		border: 1px solid var(--border);
		border-left: 3px solid var(--primary);
		border-radius: 10px;
		background: var(--surface-muted);
	}

	.sla-info-box p {
		margin: 0;
		font-size: 12.5px;
		line-height: 1.55;
		color: var(--text);
	}

	.sla-modal-foot {
		flex: 0 0 auto;
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		padding: 14px 24px;
		border-top: 1px solid var(--border);
		background: var(--surface-muted);
	}

	.sla-foot-note {
		font-size: 11.5px;
		color: var(--muted);
	}

	@media (max-width: 680px) {
		.sla-modal-head,
		.sla-modal-body,
		.sla-modal-foot {
			padding-left: 16px;
			padding-right: 16px;
		}

		.sla-grade-grid {
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}

		.sla-modal-foot {
			flex-direction: column;
			align-items: stretch;
		}
	}
</style>
