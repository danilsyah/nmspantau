<script lang="ts" module>
	export type StatTone = 'primary' | 'success' | 'warning' | 'danger' | 'neutral';

	export interface StatCardItem {
		label: string;
		value: string | number;
		hint?: string;
		tone?: StatTone;
	}
</script>

<script lang="ts">
	let {
		items,
		label = 'Ringkasan statistik',
		compact = false
	}: {
		items: StatCardItem[];
		label?: string;
		compact?: boolean;
	} = $props();
</script>

<section class="stats" class:compact aria-label={label}>
	{#each items as item (item.label)}
		<article class={`stat tone-${item.tone ?? 'primary'}`}>
			<p class="stat-label">
				<span class="stat-dot" aria-hidden="true"></span>
				{item.label}
			</p>
			<p class="stat-value">{item.value}</p>
			{#if item.hint}
				<p class="stat-hint">{item.hint}</p>
			{/if}
		</article>
	{/each}
</section>
