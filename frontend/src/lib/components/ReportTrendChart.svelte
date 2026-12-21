<script lang="ts">
	import { formatBps } from '#lib/format';
	import type { ReportChartMetric, ReportTrendBucket } from '#lib/types';

	let {
		series,
		metric = 'incidents'
	}: {
		series: ReportTrendBucket[];
		metric?: ReportChartMetric;
	} = $props();

	const uid = $props.id();
	const gradRxId = `${uid}-rx`;
	const gradTxId = `${uid}-tx`;
	const gradBarId = `${uid}-bar`;

	let hoverIndex = $state<number | null>(null);

	$effect(() => {
		void [metric, series];
		hoverIndex = null;
	});

	const width = 860;
	const height = 250;
	const plotLeft = 96;
	const plotRight = 24;
	const plotTop = 22;
	const plotBottom = 38;
	const plotWidth = width - plotLeft - plotRight;
	const plotHeight = height - plotTop - plotBottom;
	const baselineY = plotTop + plotHeight;

	const useBandCenter = $derived(metric === 'incidents' || series.length <= 14);

	function niceMax(raw: number, fallback: number): number {
		if (raw <= 0) return fallback;
		const padded = raw * 1.16;
		if (metric === 'traffic') return padded;
		const exp = Math.pow(10, Math.floor(Math.log10(padded)));
		const norm = padded / exp;
		let nice = 10;
		if (norm <= 1.2) nice = 1.2;
		else if (norm <= 1.5) nice = 1.5;
		else if (norm <= 2) nice = 2;
		else if (norm <= 2.5) nice = 2.5;
		else if (norm <= 3) nice = 3;
		else if (norm <= 4) nice = 4;
		else if (norm <= 5) nice = 5;
		else if (norm <= 6) nice = 6;
		else if (norm <= 8) nice = 8;
		return nice * exp;
	}

	const maxValue = $derived.by(() => {
		let max = 0;
		for (const item of series) {
			if (metric === 'incidents') {
				max = Math.max(max, item.incidents);
			} else if (metric === 'subscribers') {
				max = Math.max(max, item.maxPppoe, item.maxHotspot);
			} else if (metric === 'latency') {
				max = Math.max(max, item.avgLatencyMs ?? 0);
			} else {
				max = Math.max(max, item.avgRxBps, item.avgTxBps);
			}
		}
		if (metric === 'incidents') return Math.max(4, niceMax(max, 4));
		if (metric === 'latency') return Math.max(40, niceMax(max, 40));
		return niceMax(max, 10);
	});

	function xAt(index: number): number {
		if (series.length <= 1) return plotLeft + plotWidth / 2;
		if (useBandCenter) {
			const step = plotWidth / series.length;
			return plotLeft + (index + 0.5) * step;
		}
		return plotLeft + (index / (series.length - 1)) * plotWidth;
	}

	function yAt(value: number): number {
		const clamped = Math.max(0, Math.min(value, maxValue));
		return baselineY - (clamped / maxValue) * plotHeight;
	}

	function buildLinePath(getter: (item: ReportTrendBucket) => number | null): string {
		const parts: string[] = [];
		let open = false;
		for (let i = 0; i < series.length; i++) {
			const v = getter(series[i]);
			if (v === null) {
				open = false;
				continue;
			}
			parts.push(`${open ? 'L' : 'M'}${xAt(i).toFixed(1)},${yAt(v).toFixed(1)}`);
			open = true;
		}
		return parts.join(' ');
	}

	function buildAreaPath(getter: (item: ReportTrendBucket) => number | null): string {
		const segments: string[] = [];
		let current: { x: number; y: number }[] = [];

		const flush = () => {
			if (current.length >= 2) {
				const first = current[0];
				const last = current[current.length - 1];
				const line = current
					.map((pt, idx) => `${idx === 0 ? 'M' : 'L'}${pt.x.toFixed(1)},${pt.y.toFixed(1)}`)
					.join(' ');
				segments.push(
					`${line} L${last.x.toFixed(1)},${baselineY.toFixed(1)} L${first.x.toFixed(1)},${baselineY.toFixed(1)} Z`
				);
			}
			current = [];
		};

		for (let i = 0; i < series.length; i++) {
			const v = getter(series[i]);
			if (v === null) {
				flush();
				continue;
			}
			current.push({ x: xAt(i), y: yAt(v) });
		}
		flush();
		return segments.join(' ');
	}

	function formatY(v: number): string {
		if (metric === 'traffic') return formatBps(v);
		if (metric === 'latency') return `${v.toFixed(0)} ms`;
		return Math.round(v).toLocaleString('id-ID');
	}

	const gridLines = $derived(
		[0, 0.25, 0.5, 0.75, 1].map((fraction) => ({
			y: plotTop + plotHeight * fraction,
			label: formatY(maxValue * (1 - fraction)),
			isBaseline: fraction === 1
		}))
	);

	const xLabels = $derived.by(() => {
		const n = series.length;
		if (n === 0) return [];
		const maxTicks = 8;
		let indices: number[];
		if (n <= maxTicks) {
			indices = series.map((_, i) => i);
		} else {
			const step = (n - 1) / (maxTicks - 1);
			indices = Array.from({ length: maxTicks }, (_, k) => Math.round(k * step));
			indices = [...new Set(indices)];
		}
		return indices.map((i) => ({
			x: xAt(i),
			label: series[i].label,
			anchor: !useBandCenter && i === 0 ? 'start' : !useBandCenter && i === n - 1 ? 'end' : 'middle'
		}));
	});

	const barWidth = $derived(
		series.length > 0
			? Math.max(10, Math.min(44, (plotWidth / Math.max(series.length, 3)) * 0.56))
			: 24
	);

	const hitSlotWidth = $derived(
		series.length > 0 ? plotWidth / series.length : plotWidth
	);

	const summaryStats = $derived.by(() => {
		if (series.length === 0) return [];
		if (metric === 'incidents') {
			let total = 0;
			let peak = 0;
			for (const b of series) {
				total += b.incidents;
				if (b.incidents > peak) peak = b.incidents;
			}
			return [
				{ label: 'Total Putus', value: `${total.toLocaleString('id-ID')}x` },
				{ label: 'Puncak', value: `${peak.toLocaleString('id-ID')}x` }
			];
		}
		if (metric === 'subscribers') {
			let maxP = 0;
			let maxH = 0;
			for (const b of series) {
				if (b.maxPppoe > maxP) maxP = b.maxPppoe;
				if (b.maxHotspot > maxH) maxH = b.maxHotspot;
			}
			return [
				{ label: 'Puncak PPPoE', value: maxP.toLocaleString('id-ID') },
				{ label: 'Puncak Hotspot', value: maxH.toLocaleString('id-ID') }
			];
		}
		if (metric === 'latency') {
			let sum = 0;
			let cnt = 0;
			let peak = 0;
			for (const b of series) {
				if (b.avgLatencyMs !== null) {
					sum += b.avgLatencyMs;
					cnt++;
					if (b.avgLatencyMs > peak) peak = b.avgLatencyMs;
				}
			}
			const avg = cnt > 0 ? `${(sum / cnt).toFixed(1)} ms` : '—';
			return [
				{ label: 'Rata-rata', value: avg },
				{ label: 'Puncak', value: cnt > 0 ? `${peak.toFixed(1)} ms` : '—' }
			];
		}
		let maxRx = 0;
		let maxTx = 0;
		for (const b of series) {
			if (b.avgRxBps > maxRx) maxRx = b.avgRxBps;
			if (b.avgTxBps > maxTx) maxTx = b.avgTxBps;
		}
		return [
			{ label: 'Puncak Rx', value: formatBps(maxRx) },
			{ label: 'Puncak Tx', value: formatBps(maxTx) }
		];
	});

	const legendItems = $derived.by(() => {
		if (metric === 'incidents') {
			return [{ color: '#ef4444', label: 'Insiden Putus' }];
		}
		if (metric === 'subscribers') {
			return [
				{ color: '#2563eb', label: 'PPPoE Puncak' },
				{ color: '#10b981', label: 'Hotspot Puncak' }
			];
		}
		if (metric === 'latency') {
			return [
				{ color: '#2563eb', label: 'Latency Rata-rata (ms)' },
				{ color: '#f59e0b', label: 'Batas Ideal (30 ms)', dashed: true }
			];
		}
		return [
			{ color: '#10b981', label: 'Download (Rx)' },
			{ color: '#2563eb', label: 'Upload (Tx)' }
		];
	});

	const hoveredBucket = $derived(
		hoverIndex !== null && hoverIndex >= 0 && hoverIndex < series.length
			? series[hoverIndex]
			: null
	);

	const tooltipAlignRight = $derived(
		hoverIndex !== null && xAt(hoverIndex) > plotLeft + plotWidth * 0.62
	);

	const tooltipLeftPct = $derived(
		hoverIndex !== null ? (xAt(hoverIndex) / width) * 100 : 50
	);

	const showNodes = $derived(series.length <= 31);
</script>

{#if series.length === 0}
	<div class="chart-empty">
		Belum ada data ringkasan harian untuk periode terpilih. Collector mencatat ringkasan otomatis
		setiap 15 menit.
	</div>
{:else}
	<div class="report-chart-shell">
		<div class="report-chart-meta">
			<div class="report-chart-legend" aria-label="Legenda grafik">
				{#each legendItems as item (item.label)}
					<span class="report-legend-item">
						<span
							class="report-legend-swatch"
							class:dashed={Boolean(item.dashed)}
							style={`--swatch: ${item.color}`}
							aria-hidden="true"
						></span>
						{item.label}
					</span>
				{/each}
			</div>
			<div class="report-chart-kpis">
				{#each summaryStats as stat (stat.label)}
					<span class="report-chart-kpi">
						<span>{stat.label}:</span>
						<strong class="mono">{stat.value}</strong>
					</span>
				{/each}
			</div>
		</div>

		<div
			class="report-chart-stage"
			role="group"
			aria-label="Grafik tren laporan NOC"
			onmouseleave={() => (hoverIndex = null)}
		>
			<svg
				class="report-chart-svg"
				viewBox="0 0 {width} {height}"
				role="img"
				aria-label="Grafik tren laporan NOC"
			>
				<defs>
					<linearGradient id={gradRxId} x1="0" y1="0" x2="0" y2="1">
						<stop offset="0%" stop-color="#10b981" stop-opacity="0.26" />
						<stop offset="100%" stop-color="#10b981" stop-opacity="0.01" />
					</linearGradient>
					<linearGradient id={gradTxId} x1="0" y1="0" x2="0" y2="1">
						<stop offset="0%" stop-color="#2563eb" stop-opacity="0.22" />
						<stop offset="100%" stop-color="#2563eb" stop-opacity="0.01" />
					</linearGradient>
					<linearGradient id={gradBarId} x1="0" y1="0" x2="0" y2="1">
						<stop offset="0%" stop-color="#f87171" />
						<stop offset="100%" stop-color="#dc2626" />
					</linearGradient>
				</defs>

				{#each gridLines as grid (grid.y)}
					<line
						x1={plotLeft}
						x2={width - plotRight}
						y1={grid.y}
						y2={grid.y}
						class={grid.isBaseline ? 'rep-axis-base' : 'rep-grid-line'}
					/>
					<text x={plotLeft - 12} y={grid.y + 4} class="rep-axis-label" text-anchor="end">
						{grid.label}
					</text>
				{/each}

				{#if metric === 'latency' && maxValue >= 30}
					{@const slaY = yAt(30)}
					<line
						x1={plotLeft}
						x2={width - plotRight}
						y1={slaY}
						y2={slaY}
						class="rep-sla-line"
					/>
					<text x={width - plotRight} y={slaY - 5} class="rep-sla-label" text-anchor="end">
						SLA 30 ms
					</text>
				{/if}

				{#if hoverIndex !== null}
					<line
						x1={xAt(hoverIndex)}
						x2={xAt(hoverIndex)}
						y1={plotTop}
						y2={baselineY}
						class="rep-crosshair no-print"
					/>
				{/if}

				{#if metric === 'incidents'}
					{#each series as item, i (item.bucket)}
						{@const h = (item.incidents / maxValue) * plotHeight}
						{@const barY = baselineY - h}
						{@const isActive = hoverIndex === i}
						<rect
							x={xAt(i) - barWidth / 2}
							y={item.incidents > 0 ? Math.min(barY, baselineY - 3) : baselineY}
							width={barWidth}
							height={item.incidents > 0 ? Math.max(h, 3) : 0}
							rx="6"
							fill={`url(#${gradBarId})`}
							opacity={hoverIndex === null || isActive ? 0.95 : 0.45}
						/>
						{#if series.length <= 16 && item.incidents > 0}
							<text
								x={xAt(i)}
								y={Math.min(barY, baselineY - 3) - 6}
								class="rep-bar-value"
								text-anchor="middle"
							>
								{item.incidents}
							</text>
						{/if}
					{/each}
				{:else if metric === 'subscribers'}
					<path d={buildAreaPath((it) => it.maxPppoe)} fill={`url(#${gradTxId})`} />
					<path d={buildAreaPath((it) => it.maxHotspot)} fill={`url(#${gradRxId})`} />
					<path d={buildLinePath((it) => it.maxHotspot)} class="rep-line rx" />
					<path d={buildLinePath((it) => it.maxPppoe)} class="rep-line tx" />
					{#if showNodes}
						{#each series as item, i (item.bucket)}
							{@const isActive = hoverIndex === i}
							<circle
								cx={xAt(i)}
								cy={yAt(item.maxHotspot)}
								r={isActive ? 5.5 : 3.5}
								class="rep-node rx"
							/>
							<circle
								cx={xAt(i)}
								cy={yAt(item.maxPppoe)}
								r={isActive ? 5.5 : 3.5}
								class="rep-node tx"
							/>
						{/each}
					{/if}
				{:else if metric === 'latency'}
					<path d={buildAreaPath((it) => it.avgLatencyMs)} fill={`url(#${gradTxId})`} />
					<path d={buildLinePath((it) => it.avgLatencyMs)} class="rep-line tx" />
					{#if showNodes}
						{#each series as item, i (item.bucket)}
							{#if item.avgLatencyMs !== null}
								{@const isActive = hoverIndex === i}
								<circle
									cx={xAt(i)}
									cy={yAt(item.avgLatencyMs)}
									r={isActive ? 5.5 : 3.5}
									class="rep-node tx"
								/>
							{/if}
						{/each}
					{/if}
				{:else}
					<path d={buildAreaPath((it) => it.avgRxBps)} fill={`url(#${gradRxId})`} />
					<path d={buildAreaPath((it) => it.avgTxBps)} fill={`url(#${gradTxId})`} />
					<path d={buildLinePath((it) => it.avgTxBps)} class="rep-line tx" />
					<path d={buildLinePath((it) => it.avgRxBps)} class="rep-line rx" />
					{#if showNodes}
						{#each series as item, i (item.bucket)}
							{@const isActive = hoverIndex === i}
							<circle
								cx={xAt(i)}
								cy={yAt(item.avgTxBps)}
								r={isActive ? 5.5 : 3.5}
								class="rep-node tx"
							/>
							<circle
								cx={xAt(i)}
								cy={yAt(item.avgRxBps)}
								r={isActive ? 5.5 : 3.5}
								class="rep-node rx"
							/>
						{/each}
					{/if}
				{/if}

				{#each xLabels as item (`${item.x}-${item.label}`)}
					<text x={item.x} y={height - 10} class="rep-axis-label" text-anchor={item.anchor}>
						{item.label}
					</text>
				{/each}

				<!-- Interactive hover columns -->
				{#each series as item, i (item.bucket)}
					{@const slotX = useBandCenter
						? plotLeft + i * hitSlotWidth
						: i === 0
							? plotLeft
							: (xAt(i - 1) + xAt(i)) / 2}
					{@const slotRight = useBandCenter
						? plotLeft + (i + 1) * hitSlotWidth
						: i === series.length - 1
							? width - plotRight
							: (xAt(i) + xAt(i + 1)) / 2}
					<rect
						x={slotX}
						y={plotTop}
						width={Math.max(4, slotRight - slotX)}
						height={plotHeight}
						fill="transparent"
						role="presentation"
						class="rep-hit-zone no-print"
						onmouseenter={() => (hoverIndex = i)}
					/>
				{/each}
			</svg>

			{#if hoveredBucket}
				<div
					class="report-chart-tooltip no-print"
					class:align-right={tooltipAlignRight}
					style={`left: ${tooltipLeftPct.toFixed(2)}%`}
					role="status"
				>
					<div class="report-tooltip-head">{hoveredBucket.label}</div>
					{#if metric === 'incidents'}
						<div class="report-tooltip-row">
							<span class="report-tooltip-dot" style="background: #ef4444"></span>
							<span>Insiden Putus</span>
							<strong class="mono">{hoveredBucket.incidents}x</strong>
						</div>
					{:else if metric === 'subscribers'}
						<div class="report-tooltip-row">
							<span class="report-tooltip-dot" style="background: #2563eb"></span>
							<span>PPPoE</span>
							<strong class="mono">
								{Math.round(hoveredBucket.avgPppoe)} avg · {hoveredBucket.maxPppoe} max
							</strong>
						</div>
						<div class="report-tooltip-row">
							<span class="report-tooltip-dot" style="background: #10b981"></span>
							<span>Hotspot</span>
							<strong class="mono">
								{Math.round(hoveredBucket.avgHotspot)} avg · {hoveredBucket.maxHotspot} max
							</strong>
						</div>
					{:else if metric === 'latency'}
						<div class="report-tooltip-row">
							<span class="report-tooltip-dot" style="background: #2563eb"></span>
							<span>Latency</span>
							<strong class="mono">
								{hoveredBucket.avgLatencyMs !== null
									? `${hoveredBucket.avgLatencyMs.toFixed(1)} ms`
									: '—'}
							</strong>
						</div>
						<div class="report-tooltip-row">
							<span class="report-tooltip-dot" style="background: #f59e0b"></span>
							<span>Packet Loss</span>
							<strong class="mono">
								{hoveredBucket.avgPacketLoss !== null
									? `${hoveredBucket.avgPacketLoss.toFixed(2)}%`
									: '—'}
							</strong>
						</div>
					{:else}
						<div class="report-tooltip-row">
							<span class="report-tooltip-dot" style="background: #10b981"></span>
							<span>Download (Rx)</span>
							<strong class="mono">{formatBps(hoveredBucket.avgRxBps)}</strong>
						</div>
						<div class="report-tooltip-row">
							<span class="report-tooltip-dot" style="background: #2563eb"></span>
							<span>Upload (Tx)</span>
							<strong class="mono">{formatBps(hoveredBucket.avgTxBps)}</strong>
						</div>
					{/if}
				</div>
			{/if}
		</div>
	</div>
{/if}
