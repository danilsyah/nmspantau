<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';

	const from = $derived(page.url.searchParams.get('from') ?? '');
</script>

<svelte:head>
	<title>Akses ditolak · {page.data.appName} NMS</title>
</svelte:head>

<div class="error-page">
	<section class="card error-card">
		<p class="eyebrow">Kesalahan 403</p>
		<h1>Akses ditolak</h1>
		<p class="muted">
			Peran Anda tidak memiliki hak akses untuk membuka halaman
			{#if from}<span class="mono">{from}</span>{:else}ini{/if}. Hubungi administrator bila Anda
			membutuhkan akses tersebut.
		</p>
		<div class="form-actions">
			<a class="btn primary" href={resolve('/')}>Kembali ke dashboard</a>
			<form method="POST" action="/logout">
				<button class="btn ghost" type="submit">Keluar</button>
			</form>
		</div>
	</section>
</div>
