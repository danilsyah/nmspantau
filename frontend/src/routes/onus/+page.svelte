<script lang="ts">
	import { resolve } from '$app/paths';
	import '#lib/styles/onus.css';
	import OltOnuTable from '#lib/components/OltOnuTable.svelte';
	import type { ActionData, PageData } from './$types';

	let { data, form }: { data: PageData; form: ActionData } = $props();
</script>

<svelte:head>
	<title>ONU OLT · {data.appName} NMS</title>
</svelte:head>

<div class="page-header">
	<div>
		<p class="eyebrow">Monitoring FTTH</p>
		<h1>ONU OLT</h1>
		<p class="muted">
			Pantau status online/offline, MAC address, redaman optik Tx/Rx beserta grade-nya,
			uptime/downtime, dan kelola nama alias di seluruh OLT.
		</p>
	</div>
	{#if data.olts.length > 0}
		<form class="olt-filter-bar" method="GET" action={resolve('/onus')}>
			<label class="pon-select-label">
				<span>Perangkat OLT</span>
				<select
					class="pon-select"
					name="deviceId"
					value={data.selectedDeviceId ? String(data.selectedDeviceId) : ''}
					onchange={(event) => event.currentTarget.form?.submit()}
				>
					<option value="">Semua OLT ({data.olts.length})</option>
					{#each data.olts as olt (olt.id)}
						<option value={String(olt.id)}>{olt.name}</option>
					{/each}
				</select>
			</label>
		</form>
	{/if}
</div>

{#if data.apiError}
	<div class="banner danger" role="alert">{data.apiError}</div>
{/if}

<OltOnuTable
	onus={data.onus}
	summary={data.summary}
	showDeviceColumn={!data.selectedDeviceId}
	aliasAction="?/updateOnuAlias"
	notice={form?.onuNotice ?? null}
	error={form?.onuError ?? null}
	title={data.selectedDeviceId
		? `ONU pada ${data.olts.find((o) => o.id === data.selectedDeviceId)?.name ?? 'OLT'}`
		: 'Daftar ONU seluruh OLT'}
/>
