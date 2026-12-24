<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { formatDateTime } from '#lib/format';
	import type { ActionData, PageData } from './$types';

	let { data, form }: { data: PageData; form: ActionData } = $props();

	const branding = $derived(data.branding);
	const whatsapp = $derived(data.whatsapp);
	const telegram = $derived(data.telegram);
	const onuMaintenance = $derived(data.onuMaintenance);
	let appNameDraft = $derived(form?.appName || branding?.appName || 'Jaringanku');
	let brandDraft = $derived(form?.brandName || branding?.brandName || 'RT/RWNet');
	let onuArchiveDaysDraft = $derived(
		form?.autoArchiveDays !== undefined && form.autoArchiveDays !== ''
			? form.autoArchiveDays
			: String(onuMaintenance?.autoArchiveDays ?? 7)
	);

	let handledSuccess = '';
	$effect(() => {
		const message = form?.success ?? '';
		if (message && message !== handledSuccess) {
			handledSuccess = message;
			void invalidateAll();
		}
	});

	function channelBadgeLabel(settings: { enabled: boolean; active: boolean } | null): string {
		if (!settings) return 'Belum aktif';
		if (settings.enabled) return 'Aktif';
		if (!settings.active) return 'Nonaktif';
		return 'Belum aktif';
	}

	function channelBadgeTone(
		settings: { enabled: boolean; active: boolean } | null
	): 'online' | 'unknown' {
		return settings?.enabled ? 'online' : 'unknown';
	}

	const appFields = $derived(form?.appFields ?? {});
	const brandFields = $derived(form?.brandFields ?? {});
	const onuFields = $derived(form?.onuFields ?? {});
	const previewAppName = $derived(appNameDraft.trim() || 'Jaringanku');
	const previewBrand = $derived(brandDraft.trim() || 'RT/RWNet');
</script>

<svelte:head>
	<title>Pengaturan Umum · {data.appName} NMS</title>
</svelte:head>

<div class="page-header">
	<div>
		<p class="eyebrow">Pengaturan · Umum</p>
		<h1>Pengaturan Umum &amp; Brand</h1>
		<p class="muted">
			Kelola nama aplikasi yang tampil pada antarmuka dan nama brand WiFi / ISP yang digunakan pada
			header pesan notifikasi monitoring.
		</p>
	</div>
	<div class="onu-head-actions">
		<a class="btn ghost" href={resolve('/settings/notifications')}>Pengaturan notifikasi →</a>
	</div>
</div>

{#if data.apiError}
	<div class="banner danger" role="alert">{data.apiError}</div>
{/if}
{#if form?.error}
	<div class="banner danger" role="alert">{form.error}</div>
{/if}
{#if form?.success}
	<div class="banner success" role="status">{form.success}</div>
{/if}

<div class="settings-layout">
	<section class="card">
		<div class="card-head">
			<div>
				<h2 class="card-title">Nama Aplikasi</h2>
				<p class="card-subtitle">
					Digunakan pada sidebar, halaman masuk, dan judul browser. Perubahan berlaku setelah
					disimpan.
				</p>
			</div>
			{#if branding?.updatedAt}
				<span class="chip">Diubah {formatDateTime(branding.updatedAt)}</span>
			{/if}
		</div>

		<form class="settings-form" method="POST" action="?/saveAppName">
			<div class="field" class:has-error={Boolean(appFields?.appName)}>
				<label for="app-name">Nama aplikasi</label>
				<input
					id="app-name"
					name="appName"
					bind:value={appNameDraft}
					placeholder="Contoh: Jaringanku"
					minlength="2"
					maxlength="80"
					autocomplete="off"
					required
				/>
				{#if appFields?.appName}
					<p class="field-error">{appFields.appName}</p>
				{:else}
					<p class="field-hint">
						Nama aplikasi membantu pengguna mengenali sistem yang mereka akses.
					</p>
				{/if}
			</div>

			<div class="app-name-preview">
				<span class="app-name-preview-label">Pratinjau identitas aplikasi</span>
				<div class="app-name-preview-card">
					<span class="brand-mark" aria-hidden="true">
						<svg
							width="20"
							height="20"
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
						<span class="brand-name">{previewAppName}</span>
						<span class="brand-sub">Network Monitor</span>
					</span>
				</div>
			</div>

			<div class="form-actions">
				<button class="btn primary" type="submit">Simpan nama aplikasi</button>
			</div>
		</form>
	</section>

	<section class="card">
		<div class="card-head">
			<div>
				<h2 class="card-title">Nama Brand WiFi</h2>
				<p class="card-subtitle">
					Digunakan sebagai header <span class="mono">[Nama Brand]</span> pada pesan notifikasi WhatsApp
					dan Telegram.
				</p>
			</div>
			{#if branding?.updatedAt}
				<span class="chip">Diubah {formatDateTime(branding.updatedAt)}</span>
			{/if}
		</div>

		<form class="settings-form" method="POST" action="?/saveBranding">
			<div class="field" class:has-error={Boolean(brandFields?.brandName)}>
				<label for="brand-name">Nama brand WiFi / ISP</label>
				<input
					id="brand-name"
					name="brandName"
					bind:value={brandDraft}
					placeholder="Contoh: Jaringanku Fiber"
					minlength="2"
					maxlength="80"
					autocomplete="off"
					required
				/>
				{#if brandFields?.brandName}
					<p class="field-error">{brandFields.brandName}</p>
				{:else}
					<p class="field-hint">
						Berlaku otomatis untuk semua alert ONU, interface, anomali, dan pesan uji tanpa restart
						collector.
					</p>
				{/if}
			</div>

			<div class="brand-preview">
				<span class="brand-preview-label">Pratinjau pesan notifikasi ONU, PPPoE &amp; Anomali</span>
				<pre>🟢 [{previewBrand}] ONU Online
🖥️ Perangkat: OLT-E-CDATA-01
📡 Subjek: epon 0/1/2 onu 6
🔗 MAC Address: 78:1D:4A:82:FA:EC
📶 Redaman: Rx -18.24 dBm | Tx 1.89 dBm
🕒 Waktu: 17 Des 2026 12.49 WIB

🔴 [{previewBrand}] Interface Offline
🖥️ Perangkat: RO-X86
🌐 Subjek: &lt;pppoe-11wasti&gt;
🏷️ Caller ID: 78:1D:4A:82:FA:EC
🕒 Waktu: 17 Des 2026 13.05 WIB

🚨 [{previewBrand}] Anomali Flapping · ONU
🖥️ Perangkat: OLT-E-CDATA-01
📡 Subjek: epon 0/1/2 onu 6 (PON 0/1/2)
🔗 MAC Address: E4:BD:4B:B1:FE:9A
📌 Status saat ini: 🟢 Online
📈 Indikasi: Flapping berat (10 transisi, 5× putus)
🕒 Waktu: 17 Des 2026 14.05 WIB</pre>
			</div>

			<div class="form-actions">
				<button class="btn primary" type="submit">Simpan nama brand</button>
			</div>
		</form>
	</section>

	<section class="card">
		<div class="card-head">
			<div>
				<h2 class="card-title">Pemeliharaan ONU OLT</h2>
				<p class="card-subtitle">
					Arsipkan otomatis ONU yang sudah lama offline (dilepas/diganti di lapangan) agar tidak
					membebani total ONU aktif maupun skor Kesehatan Optik di Laporan NOC.
				</p>
			</div>
			{#if onuMaintenance?.updatedAt}
				<span class="chip">Diubah {formatDateTime(onuMaintenance.updatedAt)}</span>
			{/if}
		</div>

		<form class="settings-form" method="POST" action="?/saveOnuMaintenance">
			<div class="field" class:has-error={Boolean(onuFields?.autoArchiveDays)}>
				<label for="onu-auto-archive-days">Batas auto-arsip ONU offline (hari)</label>
				<input
					id="onu-auto-archive-days"
					name="autoArchiveDays"
					type="number"
					min="0"
					max="365"
					step="1"
					bind:value={onuArchiveDaysDraft}
					required
				/>
				{#if onuFields?.autoArchiveDays}
					<p class="field-error">{onuFields.autoArchiveDays}</p>
				{:else}
					<p class="field-hint">
						Default <strong>7 hari</strong>. Isi <strong>0</strong> untuk menonaktifkan auto-arsip
						(hanya arsip manual dari halaman <a class="link" href={resolve('/onus')}>ONU OLT</a>).
						ONU terarsip otomatis aktif kembali bila kembali online atau MAC baru terpasang pada
						slot tersebut.
					</p>
				{/if}
			</div>

			<div class="form-actions">
				<button class="btn primary" type="submit">Simpan &amp; terapkan</button>
			</div>
		</form>
	</section>

	<section class="card">
		<div class="card-head">
			<div>
				<h2 class="card-title">Ringkasan Kanal Notifikasi</h2>
				<p class="card-subtitle">
					Konfigurasi WhatsApp Gateway (Fonnte) dan Telegram Bot tersedia di submenu Pengaturan
					Notifikasi.
				</p>
			</div>
			<a class="btn small" href={resolve('/settings/notifications')}>Kelola notifikasi</a>
		</div>

		<dl class="settings-summary">
			<div>
				<dt>WhatsApp (Fonnte)</dt>
				<dd>
					<span class={`status ${channelBadgeTone(whatsapp)}`}>{channelBadgeLabel(whatsapp)}</span>
				</dd>
			</div>
			<div>
				<dt>Telegram Bot</dt>
				<dd>
					<span class={`status ${channelBadgeTone(telegram)}`}>{channelBadgeLabel(telegram)}</span>
				</dd>
			</div>
			<div>
				<dt>Riwayat Pengiriman</dt>
				<dd>
					<a class="link" href={resolve('/alerts')}>Lihat log notifikasi →</a>
				</dd>
			</div>
		</dl>
	</section>
</div>
