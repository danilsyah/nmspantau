<script lang="ts">
	import {
		CONNECTION_TYPE_OPTIONS,
		DEVICE_TYPE_OPTIONS,
		type ConnectionTestResult,
		type ConnectionType,
		type DeviceInput
	} from '#lib/types';

	interface Props {
		action: string;
		cancelHref: string;
		values?: Partial<DeviceInput>;
		fields?: Record<string, string>;
		submitLabel?: string;
		testUrl?: string;
		hasMikrotikPassword?: boolean;
		interfaceOptions?: string[];
	}

	let {
		action,
		cancelHref,
		values = {},
		fields = {},
		submitLabel = 'Simpan perangkat',
		testUrl,
		hasMikrotikPassword = false,
		interfaceOptions = []
	}: Props = $props();

	let formElement = $state<HTMLFormElement>();
	let connectionType = $derived<ConnectionType>(values.connectionType ?? 'snmp');
	let useTls = $derived(values.mikrotikUseTls ?? false);
	let testing = $state(false);
	let testResult = $state<ConnectionTestResult | null>(null);
	let testError = $state('');

	const isSnmp = $derived(connectionType === 'snmp');
	const portPlaceholder = $derived(
		connectionType === 'api' ? (useTls ? '8729' : '8728') : useTls ? '443' : '80'
	);
	const tlsLabel = $derived(connectionType === 'api' ? 'Gunakan API-SSL (TLS)' : 'Gunakan HTTPS');

	function collectTestPayload(form: HTMLFormElement) {
		const data = new FormData(form);

		return {
			connectionType: data.get('connectionType'),
			ipAddress: data.get('ipAddress'),
			snmpCommunity: data.get('snmpCommunity'),
			snmpVersion: data.get('snmpVersion'),
			snmpPort: Number(data.get('snmpPort')) || 0,
			mikrotikUsername: data.get('mikrotikUsername'),
			mikrotikPassword: data.get('mikrotikPassword'),
			mikrotikPort: Number(data.get('mikrotikPort')) || 0,
			mikrotikUseTls: data.get('mikrotikUseTls') === 'on'
		};
	}

	async function testConnection() {
		if (!testUrl || !formElement) {
			return;
		}
		if (!formElement.reportValidity()) {
			return;
		}

		testing = true;
		testError = '';
		testResult = null;

		try {
			const response = await fetch(testUrl, {
				method: 'POST',
				headers: { 'content-type': 'application/json' },
				body: JSON.stringify(collectTestPayload(formElement))
			});
			const payload = (await response.json().catch(() => null)) as {
				data?: ConnectionTestResult;
				error?: { message?: string };
			} | null;

			if (!response.ok || !payload?.data) {
				testError = payload?.error?.message ?? 'Uji koneksi gagal.';
				return;
			}
			testResult = payload.data;
		} catch {
			testError = 'Tidak dapat menghubungi API monitoring. Coba lagi.';
		} finally {
			testing = false;
		}
	}
</script>

<form class="device-form" method="POST" {action} bind:this={formElement}>
	<div class="field" class:has-error={Boolean(fields.name)}>
		<label for="device-name">Nama perangkat</label>
		<input
			id="device-name"
			name="name"
			value={values.name ?? ''}
			placeholder="Contoh: RB-Core-01"
			maxlength="120"
			autocomplete="off"
			required
		/>
		{#if fields.name}
			<p class="field-error">{fields.name}</p>
		{/if}
	</div>

	<div class="field">
		<label for="device-type">Tipe perangkat</label>
		<select id="device-type" name="deviceType">
			{#each DEVICE_TYPE_OPTIONS as option (option.value)}
				<option value={option.value} selected={(values.deviceType ?? 'router') === option.value}>
					{option.label}
				</option>
			{/each}
		</select>
	</div>

	<div class="field" class:has-error={Boolean(fields.connectionType)}>
		<label for="connection-type">Tipe koneksi</label>
		<select id="connection-type" name="connectionType" bind:value={connectionType}>
			{#each CONNECTION_TYPE_OPTIONS as option (option.value)}
				<option value={option.value}>{option.label}</option>
			{/each}
		</select>
		{#if fields.connectionType}
			<p class="field-error">{fields.connectionType}</p>
		{:else}
			<p class="field-hint">
				MikroTik dapat dipantau lewat SNMP, RouterOS API, atau REST API (HTTP/HTTPS).
			</p>
		{/if}
	</div>

	<div class="field" class:has-error={Boolean(fields.ipAddress)}>
		<label for="device-ip">Alamat IP</label>
		<input
			id="device-ip"
			name="ipAddress"
			value={values.ipAddress ?? ''}
			placeholder="10.10.10.1"
			inputmode="decimal"
			autocomplete="off"
			required
		/>
		{#if fields.ipAddress}
			<p class="field-error">{fields.ipAddress}</p>
		{:else}
			<p class="field-hint">Gunakan IP yang dapat dijangkau collector.</p>
		{/if}
	</div>

	{#if isSnmp}
		<div class="field" class:has-error={Boolean(fields.snmpPort)}>
			<label for="snmp-port">Port SNMP</label>
			<input
				id="snmp-port"
				name="snmpPort"
				type="number"
				min="1"
				max="65535"
				value={values.snmpPort ?? 161}
				required
			/>
			{#if fields.snmpPort}
				<p class="field-error">{fields.snmpPort}</p>
			{/if}
		</div>

		<div class="field" class:has-error={Boolean(fields.snmpVersion)}>
			<label for="snmp-version">Versi SNMP</label>
			<select id="snmp-version" name="snmpVersion">
				<option value="v2c" selected={(values.snmpVersion ?? 'v2c') === 'v2c'}>SNMP v2c</option>
				<option value="v3" selected={values.snmpVersion === 'v3'}>SNMP v3</option>
			</select>
			{#if fields.snmpVersion}
				<p class="field-error">{fields.snmpVersion}</p>
			{/if}
		</div>

		<div class="field" class:has-error={Boolean(fields.snmpCommunity)}>
			<label for="snmp-community">Community string</label>
			<input
				id="snmp-community"
				name="snmpCommunity"
				value={values.snmpCommunity ?? ''}
				placeholder="public"
				maxlength="190"
				autocomplete="off"
				spellcheck="false"
				required
			/>
			{#if fields.snmpCommunity}
				<p class="field-error">{fields.snmpCommunity}</p>
			{:else}
				<p class="field-hint">Digunakan collector SNMP untuk membaca metrik perangkat.</p>
			{/if}
		</div>
	{:else}
		<div class="field" class:has-error={Boolean(fields.mikrotikUsername)}>
			<label for="mikrotik-username">Username MikroTik</label>
			<input
				id="mikrotik-username"
				name="mikrotikUsername"
				value={values.mikrotikUsername ?? ''}
				placeholder="admin"
				maxlength="190"
				autocomplete="username"
				spellcheck="false"
				required
			/>
			{#if fields.mikrotikUsername}
				<p class="field-error">{fields.mikrotikUsername}</p>
			{:else}
				<p class="field-hint">Gunakan user khusus monitoring dengan izin baca.</p>
			{/if}
		</div>

		<div class="field" class:has-error={Boolean(fields.mikrotikPassword)}>
			<label for="mikrotik-password">Password MikroTik</label>
			<input
				id="mikrotik-password"
				name="mikrotikPassword"
				type="password"
				value=""
				placeholder={hasMikrotikPassword ? 'Password tersimpan' : 'Password RouterOS'}
				maxlength="255"
				autocomplete="new-password"
				required={!hasMikrotikPassword}
			/>
			{#if fields.mikrotikPassword}
				<p class="field-error">{fields.mikrotikPassword}</p>
			{:else if hasMikrotikPassword}
				<p class="field-hint">Kosongkan untuk mempertahankan password yang tersimpan.</p>
			{/if}
		</div>

		<div class="field" class:has-error={Boolean(fields.mikrotikPort)}>
			<label for="mikrotik-port">Port koneksi</label>
			<input
				id="mikrotik-port"
				name="mikrotikPort"
				type="number"
				min="1"
				max="65535"
				value={values.mikrotikPort || ''}
				placeholder={portPlaceholder}
			/>
			{#if fields.mikrotikPort}
				<p class="field-error">{fields.mikrotikPort}</p>
			{:else}
				<p class="field-hint">Kosongkan untuk memakai port default {portPlaceholder}.</p>
			{/if}
		</div>

		<div class="field checkbox-field">
			<label class="checkbox">
				<input type="checkbox" name="mikrotikUseTls" bind:checked={useTls} />
				{tlsLabel}
			</label>
			{#if fields.mikrotikUseTls}
				<p class="field-error">{fields.mikrotikUseTls}</p>
			{:else}
				<p class="field-hint">
					{connectionType === 'api'
						? 'Aktifkan service api-ssl di RouterOS.'
						: 'Aktifkan service www-ssl di RouterOS untuk REST API via HTTPS.'}
				</p>
			{/if}
		</div>
	{/if}

	<div class="field" style="grid-column: 1 / -1;" class:has-error={Boolean(fields.uplinkInterface)}>
		<label for="device-uplink">Interface Uplink Utama (opsional)</label>
		<input
			id="device-uplink"
			name="uplinkInterface"
			list={interfaceOptions.length > 0 ? 'device-uplink-options' : undefined}
			value={values.uplinkInterface ?? ''}
			placeholder="Contoh: vlan2345-PMY, ether1-isp, sfp-sfpplus2, atau ge 0/0/1"
			maxlength="128"
			autocomplete="off"
		/>
		{#if interfaceOptions.length > 0}
			<datalist id="device-uplink-options">
				{#each interfaceOptions as iface (iface)}
					<option value={iface}></option>
				{/each}
			</datalist>
		{/if}
		<p class="field-hint">
			Dipakai sebagai acuan throughput bandwidth Laporan NOC agar trafik tidak terakumulasi antar
			port. Kosongkan untuk deteksi otomatis.
		</p>
		{#if fields.uplinkInterface}
			<p class="field-error">{fields.uplinkInterface}</p>
		{/if}
	</div>

	<div class="form-actions">
		<button class="btn primary" type="submit">{submitLabel}</button>
		{#if testUrl}
			<button class="btn ghost" type="button" disabled={testing} onclick={testConnection}>
				{testing ? 'Menguji…' : 'Tes koneksi'}
			</button>
		{/if}
		<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- caller resolves the route -->
		<a class="btn ghost" href={cancelHref}>Batal</a>
	</div>

	{#if testUrl}
		<p class="connection-hint">
			Tes koneksi memakai nilai pada form, termasuk perubahan yang belum disimpan.
		</p>
	{/if}

	{#if testError}
		<div class="connection-result failure" role="alert">
			<p>{testError}</p>
		</div>
	{/if}

	{#if testResult}
		<div class={`connection-result ${testResult.reachable ? 'success' : 'failure'}`} role="status">
			<div class="connection-result-head">
				<strong>{testResult.reachable ? 'Koneksi berhasil' : 'Koneksi gagal'}</strong>
				{#if testResult.reachable}
					<span class="chip">{testResult.latencyMs} ms</span>
				{/if}
			</div>
			<p>{testResult.message}</p>

			{#if testResult.reachable}
				<dl class="connection-meta">
					{#if testResult.sysName || testResult.identity}
						<div>
							<dt>Identitas</dt>
							<dd class="mono">{testResult.sysName || testResult.identity}</dd>
						</div>
					{/if}
					{#if testResult.sysDescr || testResult.version}
						<div>
							<dt>Versi</dt>
							<dd class="mono">{testResult.sysDescr || testResult.version}</dd>
						</div>
					{/if}
					{#if testResult.boardName}
						<div>
							<dt>Board</dt>
							<dd class="mono">{testResult.boardName}</dd>
						</div>
					{/if}
					{#if testResult.sysUptime || testResult.uptime}
						<div>
							<dt>Uptime</dt>
							<dd class="mono">{testResult.sysUptime || testResult.uptime}</dd>
						</div>
					{/if}
					{#if testResult.cpuLoad !== undefined}
						<div>
							<dt>CPU</dt>
							<dd class="mono">{testResult.cpuLoad}%</dd>
						</div>
					{/if}
				</dl>
			{/if}
		</div>
	{/if}
</form>
