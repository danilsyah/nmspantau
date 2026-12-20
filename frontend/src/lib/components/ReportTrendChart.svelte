<script lang="ts">
	import { formatBps } from '#lib/format';
	import type { ReportTrendBucket } from '#lib/types';

	export type ReportChartMetric = 'incidents' | 'subscribers' | 'latency' | 'traffic';

	let {
		series,
		metric = 'incidents'
	}: {
		series: ReportTrendBucket[];
		metric?: ReportChartMetric;
	} = $props();

	const width = 800;
	const plotLeft = 78;
	const plotRight = 22;
	const plotTop = 16;
	const plotBottom = 34;
	const plotWidth = width - plotLeft - plotRight;
	const plotHeight = 210 - plotTop - plotBottom;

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
		if (max <= 0) return metric === 'incidents' ? 4 : 10;
		return max * 1.15;
	});

	function xAt(index: number): number {
		if (series.length <= 1) return plotLeft + plotWidth / 2;
		return plotLeft + (index / (series.length - 1)) * plotWidth;
	}

	function yAt(value: number): number {
		return plotTop + plotHeight - (value / maxValue) * plotHeight;
	}

	function buildPath(getter: (item: ReportTrendBucket) => number | null): string {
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

	function formatY(v: number): string {
		if (metric === 'traffic') return formatBps(v);
		if (metric === 'latency') return `${v.toFixed(0)} ms`;
		return String(Math.round(v));
	}

	const gridLines = $derived(
		[0, 0.25, 0.5, 0.75, 1].map((fraction) => ({
			y: plotTop + plotHeight * fraction,
			label: formatY(maxValue * (1 - fraction))
		}))
	);

	const xLabels = $derived.by(() => {
		if (series.length === 0) return [];
		const last = series.length - 1;
		const indices =
			series.length <= 6
				? series.map((_, i) => i)
				: [...new Set([0, Math.floor(last / 3), Math.floor((last * 2) / 3), last])];
		return indices.map((i) => ({
			x: xAt(i),
			label: series[i].label,
			anchor: i === 0 ? 'start' : i === last ? 'end' : 'middle'
		}));
	});

	const barWidth = $derived(
		series.length > 0 ? Math.max(8, Math.min(34, (plotWidth / series.length) * 0.55)) : 20
	);
</script>

{#if series.length === 0}
	<div class="chart-empty">
		Belum ada data ringkasan harian untuk periode terpilih. Collector mencatat ringkasan otomatis
		setiap 15 menit.
	</div>
{:else}
	<div class="chart-wrap">
		<svg class="chart" viewBox="0 0 {width} 210" role="img" aria-label="Grafik tren laporan NOC">
			{#each gridLines as grid (grid.y)}
				<line x1={plotLeft} x2={width - plotRight} y1={grid.y} y2={grid.y} class="chart-grid" />
				<text x={plotLeft - 10} y={grid.y + 4} class="chart-label" text-anchor="end">
					{grid.label}
				</text>
			{/each}

			{#if metric === 'incidents'}
				{#each series as item, i (item.bucket)}
					{@const h = (item.incidents / maxValue) * plotHeight}
					<rect
						x={xAt(i) - barWidth / 2}
						y={plotTop + plotHeight - h}
						width={barWidth}
						height={Math.max(h, item.incidents > 0 ? 2 : 0)}
						rx="4"
						fill="#dc2626"
						opacity="0.85"
					>
						<title>{item.label}: {item.incidents} kejadian putus</title>
					</rect>
				{/each}
			{:else if metric === 'subscribers'}
				<path d={buildPath((it) => it.maxHotspot)} class="chart-line rx" />
				<path d={buildPath((it) => it.maxPppoe)} class="chart-line tx" />
				{#if series.length === 1}
					<circle cx={xAt(0)} cy={yAt(series[0].maxPppoe)} r="4" fill="#2563eb" />
					<circle cx={xAt(0)} cy={yAt(series[0].maxHotspot)} r="4" fill="#10b981" />
				{/if}
			{:else if metric === 'latency'}
				<path d={buildPath((it) => it.avgLatencyMs)} class="chart-line tx" />
				{#if series.length === 1 && series[0].avgLatencyMs !== null}
					<circle cx={xAt(0)} cy={yAt(series[0].avgLatencyMs)} r="4" fill="#2563eb" />
				{/if}
			{:else}
				<path d={buildPath((it) => it.avgTxBps)} class="chart-line tx" />
				<path d={buildPath((it) => it.avgRxBps)} class="chart-line rx" />
				{#if series.length === 1}
					<circle cx={xAt(0)} cy={yAt(series[0].avgRxBps)} r="4" fill="#10b981" />
					<circle cx={xAt(0)} cy={yAt(series[0].avgTxBps)} r="4" fill="#2563eb" />
				{/if}
			{/if}

			{#each xLabels as item (item.x)}
				<text x={item.x} y="204" class="chart-label" text-anchor={item.anchor}>
					{item.label}
				</text>
			{/each}
		</svg>
	</div>
{/if}
