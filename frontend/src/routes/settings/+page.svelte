<script lang="ts">
	import { resolve } from '$app/paths';
	import { formatDateTime } from '#lib/format';
	import type { ActionData, PageData } from './$types';

	let { data, form }: { data: PageData; form: ActionData } = $props();

	const branding = $derived(data.branding);
	const whatsapp = $derived(data.whatsapp);
	const telegram = $derived(data.telegram);
	let brandDraft = $derived(form?.brandName || branding?.brandName || 'RT/RWNet');

	function channelBadgeLabel(
		settings: { enabled: boolean; active: boolean } | null
	): string {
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

	const brandFields = $derived(form?.fields ?? {});
	const previewBrand = $derived(brandDraft.trim() || 'RT/RWNet');
</script>

<svelte:head>
	<title>Pengaturan Umum · Jaringanku NMS</title>
</svelte:head>

<div class="page-header">
	<div>
		<p class="eyebrow">Pengaturan · Umum</p>
		<h1>Pengaturan Umum &amp; Brand</h1>
		<p class="muted">
			Kelola identitas nama brand WiFi / ISP yang digunakan pada header pesan notifikasi monitoring.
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
				<h2 class="card-title">Nama Brand WiFi</h2>
				<p class="card-subtitle">
					Digunakan sebagai header <span class="mono">[Nama Brand]</span> pada pesan notifikasi
					WhatsApp dan Telegram.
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
