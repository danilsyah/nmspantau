<script lang="ts">
	import '#lib/styles/login.css';
	import type { ActionData, PageData } from './$types';

	let { data, form }: { data: PageData; form: ActionData } = $props();

	let email = $derived(form?.email ?? '');
	let password = $state('');
	let showPassword = $state(false);
</script>

<svelte:head>
	<title>Masuk · {data.appName} NMS</title>
</svelte:head>

<div class="login-page">
	<section class="login-card">
		<div class="login-brand">
			<span class="brand-mark login-mark" aria-hidden="true">
				<svg
					width="24"
					height="24"
					viewBox="0 0 24 24"
					fill="none"
					stroke="currentColor"
					stroke-width="2"
				>
					<circle cx="12" cy="5" r="2.5" />
					<circle cx="5" cy="19" r="2.5" />
					<circle cx="19" cy="19" r="2.5" />
					<path d="M12 7.5v4.5M12 12l-5.5 5M12 12l5.5 5" stroke-linecap="round" />
				</svg>
			</span>
			<span>
				<span class="brand-name">{data.appName}</span>
				<span class="login-brand-sub">Network Monitoring System</span>
			</span>
		</div>

		<div class="login-heading">
			<p class="eyebrow">Portal Monitoring</p>
			<h1>Masuk ke dashboard</h1>
			<p class="muted">
				Gunakan akun yang diberikan administrator untuk mengakses monitoring jaringan RT/RWNet.
			</p>
		</div>

		{#if form?.error}
			<div class="banner danger" role="alert">{form.error}</div>
		{/if}

		<form class="settings-form login-form" method="POST">
			<input type="hidden" name="redirectTo" value={form?.redirectTo ?? data.redirectTo} />

			<div class="field">
				<label for="login-email">Email</label>
				<input
					id="login-email"
					name="email"
					type="email"
					bind:value={email}
					placeholder="nama@perusahaan.id"
					autocomplete="username"
					maxlength="190"
					required
				/>
			</div>

			<div class="field">
				<label for="login-password">Kata sandi</label>
				<input
					id="login-password"
					name="password"
					type={showPassword ? 'text' : 'password'}
					bind:value={password}
					placeholder="Masukkan kata sandi"
					autocomplete="current-password"
					maxlength="72"
					required
				/>
			</div>

			<label class="checkbox login-show">
				<input type="checkbox" bind:checked={showPassword} />
				Tampilkan kata sandi
			</label>

			<button class="btn primary login-submit" type="submit">Masuk</button>
		</form>

		<p class="login-foot">
			Sesi disimpan pada cookie aman <span class="mono">httpOnly</span> dan berlaku hingga 7 hari. Hubungi
			administrator bila lupa kata sandi atau akun dinonaktifkan.
		</p>
	</section>
</div>
