<script lang="ts">
	import { resolve } from '$app/paths';
	import { formatDateTime } from '#lib/format';
	import type { ActionData, PageData } from './$types';

	let { data, form }: { data: PageData; form: ActionData } = $props();

	let showWaToken = $state(false);
	let showTgToken = $state(false);

	const whatsapp = $derived(data.whatsapp);
	const telegram = $derived(data.telegram);
	const subscriberAlert = $derived(data.subscriberAlert);
	let selectedChannel = $derived<'whatsapp' | 'telegram'>(
		form?.channel === 'whatsapp' || form?.channel === 'telegram'
			? form.channel
			: data.initialChannel ?? 'whatsapp'
	);
	let waEnabled = $derived(whatsapp?.active ?? true);
	let tgEnabled = $derived(telegram?.active ?? true);
	let subAlertEnabled = $derived(subscriberAlert?.enabled ?? true);
	let subDropPercent = $derived(
		(form?.channel === 'subscriber' && form.dropPercent !== undefined
			? form.dropPercent
			: subscriberAlert?.dropPercent) ?? 20
	);
	let subMinSessions = $derived(
		(form?.channel === 'subscriber' && form.minSessions !== undefined
			? form.minSessions
			: subscriberAlert?.minSessions) ?? 10
	);
	let waGroupId = $derived(
		(form?.channel === 'whatsapp' ? form.groupId : '') || whatsapp?.groupId || ''
	);
	let tgChatId = $derived(
		(form?.channel === 'telegram' ? form.chatId : '') || telegram?.chatId || ''
	);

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

	const waFields = $derived(form?.channel === 'whatsapp' ? form.fields : {});
	const tgFields = $derived(form?.channel === 'telegram' ? form.fields : {});
	const subFields = $derived(form?.channel === 'subscriber' ? form.fields : {});
</script>

<svelte:head>
	<title>Pengaturan Notifikasi · {data.appName} NMS</title>
</svelte:head>

<div class="page-header">
	<div>
		<p class="eyebrow">Pengaturan · Notifikasi</p>
		<h1>Pengaturan Notifikasi</h1>
		<p class="muted">
			Pilih kanal notifikasi WhatsApp (Fonnte), Telegram Bot, atau aktifkan keduanya sekaligus untuk
			alert ONU, interface, dan anomali.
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
						bind:value={waGroupId}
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
					yang sama dengan notifikasi ONU, interface, dan anomali.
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
					Simpan pengaturan, lalu kirim pesan uji. Notifikasi ONU, interface, dan anomali berikutnya
					akan masuk ke grup tersebut.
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
						bind:value={tgChatId}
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

<section class="card" style="margin-top: 18px;">
	<div class="card-head">
		<div>
			<h2 class="card-title">Notifikasi Penurunan Massal Pelanggan (PPPoE &amp; Hotspot)</h2>
			<p class="card-subtitle">
				Kirim peringatan ke WhatsApp/Telegram bila jumlah sesi aktif pada suatu router turun drastis
				dibanding puncak 5 menit terakhir, dihitung terpisah untuk PPPoE dan Hotspot.
			</p>
		</div>
		<span class={`status ${subAlertEnabled ? 'online' : 'unknown'}`}>
			{subAlertEnabled ? 'Aktif' : 'Nonaktif'}
		</span>
	</div>

	<form class="form" method="POST" action="?/saveSubscriberAlert">
		<div class="checkbox-field">
			<label class="checkbox">
				<input type="checkbox" name="enabled" bind:checked={subAlertEnabled} />
				Aktifkan notifikasi penurunan massal pelanggan aktif
			</label>
		</div>

		<div class="field-row">
			<div class="field" class:has-error={Boolean(subFields?.dropPercent)}>
				<label for="sub-drop-percent">Ambang penurunan (%)</label>
				<input
					id="sub-drop-percent"
					name="dropPercent"
					type="number"
					min="5"
					max="90"
					step="1"
					required
					bind:value={subDropPercent}
				/>
				{#if subFields?.dropPercent}
					<p class="field-error">{subFields.dropPercent}</p>
				{:else}
					<p class="field-hint">
						Notifikasi dikirim jika jumlah aktif turun ≥ nilai ini dari puncak 5 menit terakhir
						(default 20%).
					</p>
				{/if}
			</div>

			<div class="field" class:has-error={Boolean(subFields?.minSessions)}>
				<label for="sub-min-sessions">Minimal sesi aktif</label>
				<input
					id="sub-min-sessions"
					name="minSessions"
					type="number"
					min="1"
					max="100000"
					step="1"
					required
					bind:value={subMinSessions}
				/>
				{#if subFields?.minSessions}
					<p class="field-error">{subFields.minSessions}</p>
				{:else}
					<p class="field-hint">
						Batas minimal sesi agar router berkapasitas kecil tidak memicu alarm palsu (default 10
						sesi).
					</p>
				{/if}
			</div>
		</div>

		<p class="field-hint">
			Notifikasi <strong>Pulih</strong> dikirim otomatis saat jumlah sesi kembali ≥ 90% dari sebelum
			turun. Cooldown alarm penurunan berikutnya: 30 menit per router dan layanan.
			{#if subscriberAlert?.updatedAt}
				Terakhir disimpan: {formatDateTime(subscriberAlert.updatedAt)}.
			{/if}
		</p>

		<div class="form-actions">
			<button class="btn primary" type="submit">Simpan ambang penurunan massal</button>
		</div>
	</form>
</section>
