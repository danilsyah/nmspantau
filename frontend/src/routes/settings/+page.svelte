<script lang="ts">
	import { resolve } from '$app/paths';
	import { formatDateTime } from '#lib/format';
	import type { ActionData, PageData } from './$types';

	let { data, form }: { data: PageData; form: ActionData } = $props();

	let selectedChannel = $state<'whatsapp' | 'telegram'>('whatsapp');
	let showWaToken = $state(false);
	let showTgToken = $state(false);
	let waEnabled = $state(true);
	let tgEnabled = $state(true);
	let brandDraft = $state('RT/RWNet');

	const branding = $derived(data.branding);
	const whatsapp = $derived(data.whatsapp);
	const telegram = $derived(data.telegram);

	$effect(() => {
		if (form?.channel) {
			selectedChannel = form.channel;
		} else if (data.initialChannel) {
			selectedChannel = data.initialChannel;
		}
	});

	$effect(() => {
		brandDraft =
			(form?.section === 'branding' && form.brandName) || branding?.brandName || 'RT/RWNet';
	});

	$effect(() => {
		waEnabled = whatsapp?.active ?? true;
	});

	$effect(() => {
		tgEnabled = telegram?.active ?? true;
	});

	function channelBadgeLabel(
		settings: { enabled: boolean; active: boolean; hasToken: boolean } | null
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

	const brandFields = $derived(form?.section === 'branding' ? form.fields : {});
	const waFields = $derived(form?.channel === 'whatsapp' ? form.fields : {});
	const tgFields = $derived(form?.channel === 'telegram' ? form.fields : {});
	const previewBrand = $derived(brandDraft.trim() || 'RT/RWNet');
</script>

<svelte:head>
	<title>Pengaturan Notifikasi · Jaringanku NMS</title>
</svelte:head>

<div class="page-header">
	<div>
		<p class="eyebrow">Modul sistem · Notifikasi</p>
		<h1>Pengaturan Notifikasi</h1>
		<p class="muted">
			Pilih kanal notifikasi WhatsApp (Fonnte), Telegram Bot, atau aktifkan keduanya sekaligus untuk
			alert ONU dan interface.
		</p>
	</div>
	<div class="onu-head-actions">
		<a class="btn ghost" href={resolve('/alerts')}>Riwayat notifikasi</a>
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

<div class="settings-layout" style="margin-bottom: 18px;">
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
						Berlaku otomatis untuk semua alert ONU, interface, dan pesan uji tanpa restart
						collector.
					</p>
				{/if}
			</div>

			<div class="brand-preview">
				<span class="brand-preview-label">Pratinjau pesan notifikasi ONU &amp; PPPoE</span>
				<pre>[{previewBrand}] ONU Online
Perangkat: OLT-E-CDATA-01
Subjek: epon 0/1/2 onu 6
MAC Address: 78:1D:4A:82:FA:EC
Redaman: Rx -18.24 dBm | Tx 1.89 dBm
Waktu: 17 Des 2026 12.49 WIB

[{previewBrand}] Interface Offline
Perangkat: RO-X86
Subjek: &lt;pppoe-11wasti&gt;
Caller ID: 78:1D:4A:82:FA:EC
Waktu: 17 Des 2026 13.05 WIB</pre>
			</div>

			<div class="form-actions">
				<button class="btn primary" type="submit">Simpan nama brand</button>
			</div>
		</form>
	</section>
</div>

<div class="channel-grid" role="tablist" aria-label="Pilih kanal notifikasi">
	<button
		type="button"
		role="tab"
		class="channel-card"
		class:active={selectedChannel === 'whatsapp'}
		aria-selected={selectedChannel === 'whatsapp'}
		onclick={() => (selectedChannel = 'whatsapp')}
	>
		<div class="channel-card-head">
			<div>
				<span class="channel-title">WhatsApp Gateway</span>
				<span class="channel-sub">Fonnte · Grup / Nomor WA</span>
			</div>
			<span class={`status ${channelBadgeTone(whatsapp)}`}>{channelBadgeLabel(whatsapp)}</span>
		</div>
		<p class="channel-target mono">{whatsapp?.groupId || 'Belum ada ID grup tersimpan'}</p>
	</button>

	<button
		type="button"
		role="tab"
		class="channel-card"
		class:active={selectedChannel === 'telegram'}
		aria-selected={selectedChannel === 'telegram'}
		onclick={() => (selectedChannel = 'telegram')}
	>
		<div class="channel-card-head">
			<div>
				<span class="channel-title">Telegram Bot</span>
				<span class="channel-sub">Bot API · Grup / Channel / Private Chat</span>
			</div>
			<span class={`status ${channelBadgeTone(telegram)}`}>{channelBadgeLabel(telegram)}</span>
		</div>
		<p class="channel-target mono">{telegram?.chatId || 'Belum ada Chat ID tersimpan'}</p>
	</button>
</div>

<div class="settings-layout">
	{#if selectedChannel === 'whatsapp'}
		<section class="card">
			<div class="card-head">
				<div>
					<h2 class="card-title">Status WhatsApp Gateway</h2>
					<p class="card-subtitle">
						Token dan ID grup tersimpan di database dan dibaca ulang oleh collector tanpa restart.
					</p>
				</div>
				<span class={`status ${channelBadgeTone(whatsapp)}`}>{channelBadgeLabel(whatsapp)}</span>
			</div>

			<dl class="settings-summary">
				<div>
					<dt>Token Fonnte</dt>
					<dd class="mono">{whatsapp?.tokenHint || 'Belum disimpan'}</dd>
				</div>
				<div>
					<dt>ID grup tujuan</dt>
					<dd class="mono">{whatsapp?.groupId || 'Belum disimpan'}</dd>
				</div>
				<div>
					<dt>Terakhir diubah</dt>
					<dd>{whatsapp?.updatedAt ? formatDateTime(whatsapp.updatedAt) : '—'}</dd>
				</div>
			</dl>
		</section>

		<section class="card">
			<div class="card-head">
				<div>
					<h2 class="card-title">Koneksi Fonnte</h2>
					<p class="card-subtitle">
						Masukkan token perangkat Fonnte dan ID grup WhatsApp yang akan menerima notifikasi.
					</p>
				</div>
			</div>

			<form class="settings-form" method="POST" action="?/save">
				<div class="checkbox-field">
					<label class="checkbox">
						<input type="checkbox" name="enabled" bind:checked={waEnabled} />
						Aktifkan notifikasi WhatsApp
					</label>
					<p class="field-hint">
						Hilangkan centang jika ingin menonaktifkan sementara pengiriman ke WhatsApp tanpa
						menghapus kredensial.
					</p>
				</div>

				<div class="field" class:has-error={Boolean(waFields?.token)}>
					<label for="wa-token">Token Fonnte</label>
					<input
						id="wa-token"
						name="token"
						type={showWaToken ? 'text' : 'password'}
						placeholder={whatsapp?.hasToken
							? 'Token tersimpan — isi hanya jika ingin mengganti'
							: 'Tempel token dari dashboard Fonnte'}
						maxlength="255"
						autocomplete="off"
						spellcheck="false"
						required={waEnabled && !whatsapp?.hasToken}
					/>
					{#if waFields?.token}
						<p class="field-error">{waFields.token}</p>
					{:else if whatsapp?.hasToken}
						<p class="field-hint">Kosongkan kolom ini jika token tidak ingin diganti.</p>
					{:else}
						<p class="field-hint">Token didapat dari menu perangkat di dashboard Fonnte.</p>
					{/if}
				</div>

				<div class="field" class:has-error={Boolean(waFields?.groupId)}>
					<label for="wa-group">ID grup WhatsApp</label>
					<input
						id="wa-group"
						name="groupId"
						value={(form?.channel === 'whatsapp' ? form.groupId : '') || whatsapp?.groupId || ''}
						placeholder="1203630xxxxxxxxx@g.us"
						maxlength="190"
						autocomplete="off"
						spellcheck="false"
						required={waEnabled}
					/>
					{#if waFields?.groupId}
						<p class="field-error">{waFields.groupId}</p>
					{:else}
						<p class="field-hint">
							Salin ID grup dari dashboard Fonnte. Target grup biasanya berakhiran
							<span class="mono">@g.us</span>.
						</p>
					{/if}
				</div>

				<div class="checkbox-field">
					<label class="checkbox">
						<input type="checkbox" bind:checked={showWaToken} />
						Tampilkan token
					</label>
				</div>

				<div class="form-actions">
					<button class="btn primary" type="submit">Simpan pengaturan WhatsApp</button>
				</div>
			</form>
		</section>

		<section class="card">
			<div class="card-head">
				<div>
					<h2 class="card-title">Uji pengiriman WhatsApp</h2>
					<p class="card-subtitle">
						Kirim pesan uji ke grup yang sama dengan tujuan notifikasi alert.
					</p>
				</div>
			</div>

			<div class="settings-test">
				<p class="muted">
					Simpan token dan ID grup terlebih dahulu. Pesan uji akan dikirim melalui gateway Fonnte
					yang sama dengan notifikasi ONU dan interface.
				</p>
				<form method="POST" action="?/test">
					<button class="btn" type="submit">Kirim pesan uji WhatsApp</button>
				</form>
			</div>
		</section>

		<section class="card">
			<div class="card-head">
				<div>
					<h2 class="card-title">Panduan singkat WhatsApp</h2>
					<p class="card-subtitle">Langkah menghubungkan notifikasi ke grup WhatsApp.</p>
				</div>
			</div>
			<ol class="settings-steps">
				<li>
					Buka dashboard Fonnte, lalu salin token perangkat ke kolom <strong>Token Fonnte</strong>.
				</li>
				<li>
					Ambil ID grup tujuan dari dashboard Fonnte. ID grup biasanya berakhiran <span class="mono">
						@g.us
					</span>.
				</li>
				<li>
					Simpan pengaturan, lalu kirim pesan uji. Notifikasi ONU dan interface berikutnya akan
					masuk ke grup tersebut.
				</li>
			</ol>
		</section>
	{:else}
		<section class="card">
			<div class="card-head">
				<div>
					<h2 class="card-title">Status Telegram Bot</h2>
					<p class="card-subtitle">
						Token bot dan Chat ID tersimpan di database dan dibaca ulang oleh collector tanpa
						restart.
					</p>
				</div>
				<span class={`status ${channelBadgeTone(telegram)}`}>{channelBadgeLabel(telegram)}</span>
			</div>

			<dl class="settings-summary">
				<div>
					<dt>Token Bot</dt>
					<dd class="mono">{telegram?.tokenHint || 'Belum disimpan'}</dd>
				</div>
				<div>
					<dt>Chat ID tujuan</dt>
					<dd class="mono">{telegram?.chatId || 'Belum disimpan'}</dd>
				</div>
				<div>
					<dt>Terakhir diubah</dt>
					<dd>{telegram?.updatedAt ? formatDateTime(telegram.updatedAt) : '—'}</dd>
				</div>
			</dl>
		</section>

		<section class="card">
			<div class="card-head">
				<div>
					<h2 class="card-title">Koneksi Telegram Bot</h2>
					<p class="card-subtitle">
						Masukkan token bot dari <span class="mono">@BotFather</span> dan Chat ID tujuan (akun,
						grup, atau channel).
					</p>
				</div>
			</div>

			<form class="settings-form" method="POST" action="?/saveTelegram">
				<div class="checkbox-field">
					<label class="checkbox">
						<input type="checkbox" name="enabled" bind:checked={tgEnabled} />
						Aktifkan notifikasi Telegram
					</label>
					<p class="field-hint">
						Anda dapat mengaktifkan Telegram saja, WhatsApp saja, atau keduanya bersamaan.
					</p>
				</div>

				<div class="field" class:has-error={Boolean(tgFields?.botToken)}>
					<label for="tg-token">Token Bot Telegram</label>
					<input
						id="tg-token"
						name="botToken"
						type={showTgToken ? 'text' : 'password'}
						placeholder={telegram?.hasToken
							? 'Token tersimpan — isi hanya jika ingin mengganti'
							: '123456789:ABCdefGHIjklMNOpqrSTUvwxYZ'}
						maxlength="255"
						autocomplete="off"
						spellcheck="false"
						required={tgEnabled && !telegram?.hasToken}
					/>
					{#if tgFields?.botToken}
						<p class="field-error">{tgFields.botToken}</p>
					{:else if telegram?.hasToken}
						<p class="field-hint">Kosongkan kolom ini jika token bot tidak ingin diganti.</p>
					{:else}
						<p class="field-hint">
							Buat bot lewat <span class="mono">@BotFather</span> di Telegram lalu salin token HTTP
							API-nya.
						</p>
					{/if}
				</div>

				<div class="field" class:has-error={Boolean(tgFields?.chatId)}>
					<label for="tg-chat-id">Chat ID Telegram</label>
					<input
						id="tg-chat-id"
						name="chatId"
						value={(form?.channel === 'telegram' ? form.chatId : '') || telegram?.chatId || ''}
						placeholder="-1001234567890"
						maxlength="190"
						autocomplete="off"
						spellcheck="false"
						required={tgEnabled}
					/>
					{#if tgFields?.chatId}
						<p class="field-error">{tgFields.chatId}</p>
					{:else}
						<p class="field-hint">
							Gunakan ID grup (diawali <span class="mono">-100...</span>), ID chat pribadi (angka),
							atau username channel publik (<span class="mono">@nama_channel</span>).
						</p>
					{/if}
				</div>

				<div class="checkbox-field">
					<label class="checkbox">
						<input type="checkbox" bind:checked={showTgToken} />
						Tampilkan token
					</label>
				</div>

				<div class="form-actions">
					<button class="btn primary" type="submit">Simpan pengaturan Telegram</button>
				</div>
			</form>
		</section>

		<section class="card">
			<div class="card-head">
				<div>
					<h2 class="card-title">Uji pengiriman Telegram</h2>
					<p class="card-subtitle">
						Kirim pesan uji ke chat atau grup Telegram yang tersimpan.
					</p>
				</div>
			</div>

			<div class="settings-test">
				<p class="muted">
					Pastikan bot sudah ditambahkan ke grup tujuan (atau sudah dikirimi <span class="mono">
						/start
					</span> untuk chat pribadi) sebelum menguji pengiriman.
				</p>
				<form method="POST" action="?/testTelegram">
					<button class="btn" type="submit">Kirim pesan uji Telegram</button>
				</form>
			</div>
		</section>

		<section class="card">
			<div class="card-head">
				<div>
					<h2 class="card-title">Panduan singkat Telegram</h2>
					<p class="card-subtitle">Langkah menghubungkan bot Telegram ke notifikasi monitoring.</p>
				</div>
			</div>
			<ol class="settings-steps">
				<li>
					Buka <span class="mono">@BotFather</span> di Telegram, jalankan
					<span class="mono">/newbot</span>, lalu salin token bot yang diberikan ke kolom
					<strong>Token Bot Telegram</strong>.
				</li>
				<li>
					Tambahkan bot ke grup monitoring Anda (atau kirim <span class="mono">/start</span> ke bot
					untuk chat pribadi), lalu ambil Chat ID lewat bot seperti
					<span class="mono">@userinfobot</span> atau endpoint
					<span class="mono">api.telegram.org/bot&lt;TOKEN&gt;/getUpdates</span>.
				</li>
				<li>
					Simpan pengaturan, lalu klik <strong>Kirim pesan uji Telegram</strong> untuk memastikan
					pesan masuk.
				</li>
			</ol>
		</section>
	{/if}
</div>
