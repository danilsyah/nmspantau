<script lang="ts">
	import { formatBps } from '#lib/format';
	import type { TrafficPoint } from '#lib/types';

	let { points }: { points: TrafficPoint[] } = $props();

	const width = 800;
	const plotLeft = 62;
	const plotRight = 14;
	const plotTop = 14;
	const plotBottom = 32;
	const plotWidth = width - plotLeft - plotRight;
	const plotHeight = 220 - plotTop - plotBottom;

	const maxValue = $derived.by(() => {
		let max = 0;
		for (const point of points) {
			if (point.rxBps > max) max = point.rxBps;
			if (point.txBps > max) max = point.txBps;
		}
		return max > 0 ? max * 1.1 : 1;
	});

	function xAt(index: number): number {
		if (points.length === 1) return plotLeft + plotWidth / 2;
		return plotLeft + (index / (points.length - 1)) * plotWidth;
	}

	function yAt(value: number): number {
		return plotTop + plotHeight - (value / maxValue) * plotHeight;
	}

	function line(key: 'rxBps' | 'txBps'): string {
		return points
			.map((point, index) => {
				const command = index === 0 ? 'M' : 'L';
				return `${command}${xAt(index).toFixed(1)},${yAt(point[key]).toFixed(1)}`;
			})
			.join(' ');
	}

	function area(key: 'rxBps' | 'txBps'): string {
		if (points.length === 0) return '';
		const baseline = plotTop + plotHeight;
		return `${line(key)} L${xAt(points.length - 1).toFixed(1)},${baseline} L${xAt(0).toFixed(1)},${baseline} Z`;
	}

	const gridLines = $derived(
		[0, 0.25, 0.5, 0.75, 1].map((fraction) => ({
			y: plotTop + plotHeight * fraction,
			label: formatBps(maxValue * (1 - fraction))
		}))
	);

	const timeLabels = $derived.by(() => {
		if (points.length === 0) return [];
		const indexes = [...new Set([0, Math.floor((points.length - 1) / 2), points.length - 1])];
		return indexes.map((index) => ({
			x: xAt(index),
			label: formatClock(points[index].recordedAt)
		}));
	});

	function formatClock(raw: string): string {
		const date = new Date(raw);
		if (Number.isNaN(date.getTime())) return '';
		return new Intl.DateTimeFormat('id-ID', {
			hour: '2-digit',
			minute: '2-digit',
			hour12: false,
			timeZone: 'Asia/Jakarta'
		}).format(date);
	}
</script>

{#if points.length === 0}
	<div class="chart-empty">
		Belum ada sampel trafik. Collector akan mengisi grafik setelah polling pertama.
	</div>
{:else}
	<div class="chart-wrap">
		<svg
			class="chart"
			viewBox="0 0 {width} 220"
			role="img"
			aria-label="Grafik throughput jaringan, garis hijau trafik masuk dan garis biru trafik keluar"
		>
			<defs>
				<linearGradient id="rx-fill" x1="0" y1="0" x2="0" y2="1">
					<stop offset="0%" stop-color="#10b981" stop-opacity="0.28" />
					<stop offset="100%" stop-color="#10b981" stop-opacity="0.02" />
				</linearGradient>
			</defs>

			{#each gridLines as grid (grid.y)}
				<line x1={plotLeft} x2={width - plotRight} y1={grid.y} y2={grid.y} class="chart-grid" />
				<text x={plotLeft - 10} y={grid.y + 4} class="chart-label" text-anchor="end">
					{grid.label}
				</text>
			{/each}

			<path d={area('rxBps')} fill="url(#rx-fill)" />
			<path d={line('txBps')} class="chart-line tx" />
			<path d={line('rxBps')} class="chart-line rx" />

			{#each timeLabels as label (label.x)}
				<text x={label.x} y="216" class="chart-label" text-anchor="middle">
					{label.label}
				</text>
			{/each}
		</svg>
	</div>
{/if}
