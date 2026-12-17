<script lang="ts">
	import { resolve } from '$app/paths';
	import DeviceForm from '#lib/components/DeviceForm.svelte';
	import type { ActionData, PageData } from './$types';

	let { data, form }: { data: PageData; form: ActionData } = $props();
</script>

<svelte:head>
	<title>Tambah perangkat · {data.appName} NMS</title>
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
		<h1>Tambah perangkat</h1>
		<p class="muted">Daftarkan router, switch, OLT, atau ONU yang akan dipantau.</p>
	</div>
</div>

{#if form?.error}
	<div class="banner danger" role="alert">{form.error}</div>
{/if}

<div class="form-page">
	<section class="card">
		<div class="card-head">
			<div>
				<h2 class="card-title">Informasi perangkat</h2>
				<p class="card-subtitle">
					Pastikan alamat IP dan kredensial koneksi dapat dijangkau collector.
				</p>
			</div>
		</div>

		<DeviceForm
			action="?/create"
			cancelHref={resolve('/devices')}
			values={form?.values}
			fields={form?.fields}
			submitLabel="Simpan perangkat"
		/>
	</section>
</div>
