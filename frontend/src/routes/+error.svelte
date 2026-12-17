<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
</script>

<svelte:head>
	<title>{page.status} · {page.data.appName} NMS</title>
</svelte:head>

<div class="error-page">
	<section class="card error-card">
		<p class="eyebrow">Kesalahan {page.status}</p>
		<h1>
			{page.status === 403
				? 'Akses ditolak'
				: page.status === 404
					? 'Halaman tidak ditemukan'
					: 'Terjadi kesalahan'}
		</h1>
		<p class="muted">{page.error?.message ?? 'Permintaan tidak dapat diproses.'}</p>
		<div class="form-actions">
			<a class="btn primary" href={resolve('/')}>Kembali ke dashboard</a>
		</div>
	</section>
</div>
