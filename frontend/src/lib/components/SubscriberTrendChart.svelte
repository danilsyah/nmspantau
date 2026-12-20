<script lang="ts" module>
	const axisClockFormatter = new Intl.DateTimeFormat('id-ID', {
		hour: '2-digit',
		minute: '2-digit',
		hour12: false,
		timeZone: 'Asia/Jakarta'
	});
</script>

<script lang="ts">
	import type { SubscriberRange, SubscriberTrendPoint } from '#lib/types';

	let { points, range = '1h' }: { points: SubscriberTrendPoint[]; range?: SubscriberRange } =
		$props();

	const width = 800;
	const plotLeft = 64;
	const plotRight = 22;
	const plotTop = 16;
	const plotBottom = 34;
	const plotWidth = width - plotLeft - plotRight;
	const plotHeight = 220 - plotTop - plotBottom;

	const rangeMs = $derived(range === '1h' ? 3600_000 : range === '6h' ? 6 * 3600_000 : 24 * 3600_000);
	// Break the SVG path when consecutive samples are farther apart than 3 buckets
	// so router unreachable periods show a visible gap on the chart.
	const maxGapMs = $derived(range === '1h' ? 120_000 : range === '6h' ? 420_000 : 960_000);

	const parsed = $derived.by(() =>
		points
			.map((point) => ({
				...point,
				ts: new Date(point.recordedAt).getTime()
			}))
			.filter((point) => !Number.isNaN(point.ts))
			.sort((a, b) => a.ts - b.ts)
	);

	const timeBounds = $derived.by(() => {
		if (parsed.length === 0) return { min: 0, max: 1 };
		const lastTs = parsed[parsed.length - 1].ts;
		const firstTs = parsed[0].ts;
		const min = Math.min(firstTs, lastTs - rangeMs);
		const max = lastTs > min ? lastTs : min + 1;
		return { min, max };
	});

	const maxValue = $derived.by(() => {
		let max = 0;
		for (const point of parsed) {
			if (point.pppoeCount > max) max = point.pppoeCount;
			if (point.hotspotCount > max) max = point.hotspotCount;
		}
		if (max <= 4) return 4;
		return Math.ceil((max * 1.12) / 4) * 4;
	});

	function xAtTs(ts: number): number {
		const span = timeBounds.max - timeBounds.min;
		if (span <= 0) return plotLeft + plotWidth / 2;
		return plotLeft + ((ts - timeBounds.min) / span) * plotWidth;
	}

	function yAt(value: number): number {
		return plotTop + plotHeight - (value / maxValue) * plotHeight;
	}

	function buildSegmentedPath(key: 'pppoeCount' | 'hotspotCount'): string {
		if (parsed.length === 0) return '';
		const parts: string[] = [];
		for (let i = 0; i < parsed.length; i++) {
			const pt = parsed[i];
			const isBreak = i === 0 || pt.ts - parsed[i - 1].ts > maxGapMs;
			const cmd = isBreak ? 'M' : 'L';
			parts.push(`${cmd}${xAtTs(pt.ts).toFixed(1)},${yAt(pt[key]).toFixed(1)}`);
		}
		return parts.join(' ');
	}

	function buildSegmentedAreas(key: 'pppoeCount' | 'hotspotCount'): string[] {
		if (parsed.length < 2) return [];
		const baseline = plotTop + plotHeight;
		const areas: string[] = [];
		let seg: typeof parsed = [];

		const flush = () => {
			if (seg.length >= 2) {
				const d = seg
					.map((pt, idx) => `${idx === 0 ? 'M' : 'L'}${xAtTs(pt.ts).toFixed(1)},${yAt(pt[key]).toFixed(1)}`)
					.join(' ');
				const lastX = xAtTs(seg[seg.length - 1].ts).toFixed(1);
				const firstX = xAtTs(seg[0].ts).toFixed(1);
				areas.push(`${d} L${lastX},${baseline} L${firstX},${baseline} Z`);
			}
			seg = [];
		};

		for (let i = 0; i < parsed.length; i++) {
			if (i > 0 && parsed[i].ts - parsed[i - 1].ts > maxGapMs) {
				flush();
			}
			seg.push(parsed[i]);
		}
		flush();
		return areas;
	}

	const gridLines = $derived(
		[0, 0.25, 0.5, 0.75, 1].map((fraction) => ({
			y: plotTop + plotHeight * fraction,
			label: String(Math.round(maxValue * (1 - fraction)))
		}))
	);

	const timeLabels = $derived.by(() => {
		if (parsed.length === 0) return [];
		const { min, max } = timeBounds;
		const mid = min + (max - min) / 2;
		return [
			{ x: plotLeft, label: formatClock(min), anchor: 'start' },
			{ x: plotLeft + plotWidth / 2, label: formatClock(mid), anchor: 'middle' },
			{ x: plotLeft + plotWidth, label: formatClock(max), anchor: 'end' }
		];
	});

	function formatClock(ts: number): string {
		const date = new Date(ts);
		if (Number.isNaN(date.getTime())) return '';
		return axisClockFormatter.format(date);
	}
</script>

{#if parsed.length === 0}
	<div class="chart-empty">
		Belum ada sampel tren pelanggan aktif. Collector akan mengisi grafik setelah polling router
		berikutnya.
	</div>
{:else}
	<div class="chart-wrap">
		<svg
			class="chart"
			viewBox="0 0 {width} 220"
			role="img"
			aria-label="Grafik tren pelanggan aktif, garis biru PPPoE dan garis hijau Hotspot"
		>
			<defs>
				<linearGradient id="sub-pppoe-fill" x1="0" y1="0" x2="0" y2="1">
					<stop offset="0%" stop-color="#2563eb" stop-opacity="0.22" />
					<stop offset="100%" stop-color="#2563eb" stop-opacity="0.02" />
				</linearGradient>
			</defs>

			{#each gridLines as grid (grid.y)}
				<line x1={plotLeft} x2={width - plotRight} y1={grid.y} y2={grid.y} class="chart-grid" />
				<text x={plotLeft - 10} y={grid.y + 4} class="chart-label" text-anchor="end">
					{grid.label}
				</text>
			{/each}

			{#each buildSegmentedAreas('pppoeCount') as d, i (`pppoe-area-${i}`)}
				<path {d} fill="url(#sub-pppoe-fill)" />
			{/each}
			<path d={buildSegmentedPath('hotspotCount')} class="chart-line rx" />
			<path d={buildSegmentedPath('pppoeCount')} class="chart-line tx" />

			{#if parsed.length === 1}
				<circle
					cx={xAtTs(parsed[0].ts)}
					cy={yAt(parsed[0].pppoeCount)}
					r="3.5"
					fill="#2563eb"
				/>
				<circle
					cx={xAtTs(parsed[0].ts)}
					cy={yAt(parsed[0].hotspotCount)}
					r="3.5"
					fill="#10b981"
				/>
			{/if}

			{#each timeLabels as label (label.x)}
				<text x={label.x} y="216" class="chart-label" text-anchor={label.anchor}>
					{label.label}
				</text>
			{/each}
		</svg>
	</div>
{/if}
