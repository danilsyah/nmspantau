<script lang="ts">
	import { enhance } from '$app/forms';
	import { resolve } from '$app/paths';
	import { page as appPage } from '$app/state';
	import { SvelteSet } from 'svelte/reactivity';
	import '#lib/styles/onus.css';
	import StatGrid from '#lib/components/StatGrid.svelte';
	import TablePagination from '#lib/components/TablePagination.svelte';
	import {
		formatDateTime,
		formatDbm,
		formatDurationSeconds,
		formatShortDateTime
	} from '#lib/format';
	import {
		RX_GRADE_THRESHOLDS,
		rxGrade,
		rxGradeLabel,
		statusLabel,
		type OltOnu,
		type OltOnuSummary,
		type RxGrade
	} from '#lib/types';

	type OnuRow = OltOnu & { deviceName?: string };
	type SortKey = 'pon' | 'device' | 'name' | 'mac' | 'status' | 'rxPower' | 'grade' | 'uptime';
	type SortDirection = 'asc' | 'desc';

	let {
		onus,
		summary,
		showDeviceColumn = false,
		syncAction,
		aliasAction = '?/updateOnuAlias',
		archiveAction = '?/archiveOnu',
		restoreAction = '?/restoreOnu',
		notice = null,
		error = null,
		title = 'Monitoring ONU OLT',
		subtitle = 'Pantau status online/offline, MAC address, redaman optik Tx/Rx dan grade-nya, uptime/downtime, serta nama alias.'
	}: {
		onus: OnuRow[];
		summary: OltOnuSummary;
		showDeviceColumn?: boolean;
		syncAction?: string;
		aliasAction?: string;
		archiveAction?: string;
		restoreAction?: string;
		notice?: string | null;
		error?: string | null;
		title?: string;
		subtitle?: string;
	} = $props();

	let search = $state('');
	let statusFilter = $state<'all' | 'online' | 'offline' | 'archived'>('all');
	let ponFilter = $state('all');
	let gradeFilter = $state('all');
	let sortKey = $state<SortKey | null>(null);
	let sortDirection = $state<SortDirection>('asc');
	let page = $state(1);
	let pageSize = $state(25);
	const canManageTasks = $derived(
		((appPage.data.permissions as string[] | undefined) ?? []).includes('tasks.manage')
	);
	const canManageOnus = $derived(
		((appPage.data.permissions as string[] | undefined) ?? []).includes('onus.manage')
	);
	const showActionColumn = $derived(canManageTasks || canManageOnus);
	let busyOnuId = $state<number | null>(null);

	function onuTaskQuery(item: OnuRow): string {
		const isWeak = item.rxPowerDbm !== null && item.rxPowerDbm < RX_GRADE_THRESHOLDS.weakBelow;
		const title = isWeak
			? `Cek redaman lemah ONU ${item.displayName} (${item.rxPowerDbm?.toFixed(2)} dBm)`
			: item.status === 'offline'
				? `Cek ONU offline ${item.displayName}`
				: `Perawatan ONU ${item.displayName}`;
		const prio =
			item.status === 'offline' ||
			(item.rxPowerDbm !== null && item.rxPowerDbm < RX_GRADE_THRESHOLDS.criticalBelow)
				? 'critical'
				: 'high';
		const subject = `${item.ponPort || 'PON'} · ONU #${item.onuNumber} (${item.displayName})`;
		const parts = [
			'new=1',
			`title=${encodeURIComponent(title)}`,
			`deviceId=${item.deviceId}`,
			`subject=${encodeURIComponent(subject)}`,
			'category=optical',
			`priority=${prio}`
		];
		return `?${parts.join('&')}`;
	}
	let editingOnuId = $state<number | null>(null);
	let aliasDraft = $state('');
	let syncing = $state(false);
	let savingAliasId = $state<number | null>(null);

	const ponPorts = $derived.by(() => {
		const set = new SvelteSet<string>();
		for (const item of onus) {
			if (item.ponPort) {
				set.add(item.ponPort);
			}
		}
		return [...set].sort((a, b) => a.localeCompare(b, undefined, { numeric: true }));
	});

	function resolveStartedAt(item: OnuRow): string | null {
		if (item.status === 'online') {
			const recorded = item.statusChangedAt ?? item.lastOnlineAt;
			if (item.uptimeSeconds !== null && item.uptimeSeconds !== undefined) {
				const refMs = item.lastPolledAt ? Date.parse(item.lastPolledAt) : Date.now();
				if (!Number.isNaN(refMs)) {
					const derivedMs = refMs - item.uptimeSeconds * 1000;
					const recordedMs = recorded ? Date.parse(recorded) : Number.NaN;
					if (Number.isNaN(recordedMs) || Math.abs(derivedMs - recordedMs) > 120_000) {
						return new Date(derivedMs).toISOString();
					}
				}
			}
			return recorded;
		}
		if (item.status === 'offline') {
			return item.statusChangedAt ?? item.lastOfflineAt;
		}
		return null;
	}

	// Grade hanya dihitung untuk ONU online yang memiliki pembacaan daya Rx.
	function gradeOf(item: OnuRow): RxGrade | null {
		return item.status === 'online' ? rxGrade(item.rxPowerDbm) : null;
	}

	const gradeCounts = $derived.by(() => {
		const counts: Record<RxGrade | 'none', number> = { A: 0, B: 0, C: 0, none: 0 };
		for (const item of onus) {
			if (item.archivedAt) continue;
			const grade = gradeOf(item);
			counts[grade ?? 'none'] += 1;
		}
		return counts;
	});

	const filteredOnus = $derived.by(() => {
		const term = search.trim().toLowerCase();
		return onus.filter((item) => {
			const isArchived = Boolean(item.archivedAt);
			if (statusFilter === 'archived') {
				if (!isArchived) return false;
			} else {
				if (isArchived) return false;
				if (statusFilter !== 'all' && item.status !== statusFilter) {
					return false;
				}
			}
			if (ponFilter !== 'all' && item.ponPort !== ponFilter) {
				return false;
			}
			if (gradeFilter !== 'all' && (gradeOf(item) ?? 'none') !== gradeFilter) {
				return false;
			}
			if (!term) {
				return true;
			}
			return (
				item.alias.toLowerCase().includes(term) ||
				item.oltName.toLowerCase().includes(term) ||
				item.displayName.toLowerCase().includes(term) ||
				item.macAddress.toLowerCase().includes(term) ||
				item.ponPort.toLowerCase().includes(term) ||
				(item.deviceName ?? '').toLowerCase().includes(term)
			);
		});
	});

	// Nilai null selalu ditempatkan di akhir, baik urut naik maupun turun.
	function sortValue(item: OnuRow, key: SortKey): string | number | null {
		switch (key) {
			case 'pon':
				return `${item.ponPort}|${String(item.onuNumber).padStart(10, '0')}`;
			case 'device':
				return item.deviceName ?? '';
			case 'name':
				return item.displayName;
			case 'mac':
				return item.macAddress;
			case 'status':
				return { online: 0, offline: 1, unknown: 2 }[item.status];
			case 'rxPower':
				return item.rxPowerDbm;
			case 'grade': {
				const grade = gradeOf(item);
				return grade ? { A: 0, B: 1, C: 2 }[grade] : null;
			}
			case 'uptime':
				return item.status === 'online'
					? item.uptimeSeconds
					: item.status === 'offline'
						? item.downtimeSeconds
						: null;
		}
	}

	function compareSortValues(a: string | number, b: string | number): number {
		if (typeof a === 'number' && typeof b === 'number') {
			return a - b;
		}
		return String(a).localeCompare(String(b), undefined, { numeric: true, sensitivity: 'base' });
	}

	const sortedOnus = $derived.by(() => {
		if (!sortKey) {
			return filteredOnus;
		}
		const key = sortKey;
		const direction = sortDirection === 'asc' ? 1 : -1;
		return [...filteredOnus].sort((a, b) => {
			const left = sortValue(a, key);
			const right = sortValue(b, key);
			if (left === null || right === null) {
				if (left === right) return 0;
				return left === null ? 1 : -1;
			}
			return compareSortValues(left, right) * direction;
		});
	});

	const totalPages = $derived(Math.max(1, Math.ceil(sortedOnus.length / pageSize)));
	const currentPage = $derived(Math.min(Math.max(1, page), totalPages));
	const paginatedOnus = $derived(
		sortedOnus.slice((currentPage - 1) * pageSize, currentPage * pageSize)
	);

	$effect(() => {
		void [search, statusFilter, ponFilter, gradeFilter, sortKey, sortDirection];
		page = 1;
	});

	function toggleSort(key: SortKey) {
		if (sortKey === key) {
			sortDirection = sortDirection === 'asc' ? 'desc' : 'asc';
			return;
		}
		sortKey = key;
		sortDirection = 'asc';
	}

	function sortAria(key: SortKey): 'ascending' | 'descending' | 'none' {
		if (sortKey !== key) return 'none';
		return sortDirection === 'asc' ? 'ascending' : 'descending';
	}

	function resetFilters() {
		search = '';
		statusFilter = 'all';
		ponFilter = 'all';
		gradeFilter = 'all';
	}

	function startEditAlias(item: OnuRow) {
		editingOnuId = item.id;
		aliasDraft = item.alias || item.oltName || '';
	}

	function cancelEditAlias() {
		editingOnuId = null;
		aliasDraft = '';
	}

	function rxSignalClass(rx: number | null): string {
		if (rx === null) return '';
		if (rx < RX_GRADE_THRESHOLDS.criticalBelow) return 'signal-bad';
		if (rx < RX_GRADE_THRESHOLDS.weakBelow) return 'signal-warn';
		return 'signal-good';
	}
</script>

{#snippet sortableHeader(key: SortKey, label: string)}
	<th scope="col" aria-sort={sortAria(key)}>
		<button
			type="button"
			class="sort-button"
			onclick={() => toggleSort(key)}
			aria-label={`Urutkan berdasarkan ${label}`}
		>
			<span>{label}</span>
			<span class="sort-indicator" class:active={sortKey === key} aria-hidden="true">
				{sortKey !== key ? '↕' : sortDirection === 'asc' ? '↑' : '↓'}
			</span>
		</button>
	</th>
{/snippet}

<section class="card onu-section">
	<div class="card-head">
		<div>
			<h2 class="card-title">{title}</h2>
			<p class="card-subtitle">{subtitle}</p>
		</div>
		<div class="onu-head-actions">
			<span class="chip">
				{filteredOnus.length} dari {statusFilter === 'archived' ? summary.archived : summary.total} ONU
			</span>
			{#if syncAction}
				<form
					method="POST"
					action={syncAction}
					use:enhance={() => {
						syncing = true;
						return async ({ update }) => {
							await update();
							syncing = false;
						};
					}}
				>
					<button class="btn primary small" type="submit" disabled={syncing}>
						{syncing ? 'Menyinkronkan…' : 'Sinkronkan ONU'}
					</button>
				</form>
			{/if}
		</div>
	</div>

	{#if notice}
		<div class="onu-banner-wrap">
			<div class="banner success" role="status">{notice}</div>
		</div>
	{/if}

	{#if error}
		<div class="onu-banner-wrap">
			<div class="banner danger" role="alert">{error}</div>
		</div>
	{/if}

	<StatGrid
		compact
		label="Ringkasan ONU OLT"
		items={[
			{ label: 'Total ONU', value: summary.total, tone: 'primary' },
			{ label: 'Online', value: summary.online, tone: 'success' },
			{ label: 'Offline', value: summary.offline, tone: 'danger' },
			{ label: 'Redaman lemah (< -27 dBm)', value: summary.weakSignal, tone: 'warning' }
		]}
	/>

	<div class="toolbar">
		<label class="search">
			<svg
				width="16"
				height="16"
				viewBox="0 0 24 24"
				fill="none"
				stroke="currentColor"
				stroke-width="2"
			>
				<circle cx="11" cy="11" r="7" />
				<path d="M20 20l-3.2-3.2" stroke-linecap="round" />
			</svg>
			<input
				type="search"
				placeholder="Cari alias, nama OLT, MAC address, atau PON…"
				aria-label="Cari ONU"
				bind:value={search}
			/>
		</label>

		{#if ponPorts.length > 0}
			<select class="pon-select" aria-label="Filter PON port" bind:value={ponFilter}>
				<option value="all">Semua PON</option>
				{#each ponPorts as port (port)}
					<option value={port}>PON {port}</option>
				{/each}
			</select>
		{/if}

		<select class="pon-select" aria-label="Filter grade redaman Rx" bind:value={gradeFilter}>
			<option value="all">Semua grade</option>
			<option value="A">A · Baik ({gradeCounts.A})</option>
			<option value="B">B · Lemah ({gradeCounts.B})</option>
			<option value="C">C · Kritis ({gradeCounts.C})</option>
			<option value="none">Tanpa data ({gradeCounts.none})</option>
		</select>

		<div class="filter-tabs" role="group" aria-label="Filter status ONU">
			<button
				type="button"
				class:active={statusFilter === 'all'}
				onclick={() => (statusFilter = 'all')}
			>
				Semua ({summary.total})
			</button>
			<button
				type="button"
				class:active={statusFilter === 'online'}
				onclick={() => (statusFilter = 'online')}
			>
				Online ({summary.online})
			</button>
			<button
				type="button"
				class:active={statusFilter === 'offline'}
				onclick={() => (statusFilter = 'offline')}
			>
				Offline ({summary.offline})
			</button>
			<button
				type="button"
				class:active={statusFilter === 'archived'}
				onclick={() => (statusFilter = 'archived')}
			>
				Diarsipkan ({summary.archived ?? 0})
			</button>
		</div>
	</div>

	{#if onus.length === 0}
		<div class="empty">
			<h3>Belum ada data ONU</h3>
			<p>
				Collector akan mengambil daftar ONU secara otomatis, atau klik tombol
				<strong>Sinkronkan ONU</strong> untuk menarik data langsung dari OLT.
			</p>
		</div>
	{:else if filteredOnus.length === 0}
		<div class="empty">
			<h3>Tidak ada ONU yang cocok</h3>
			<p>Coba ubah filter status, PON port, grade redaman Rx, atau kata kunci pencarian.</p>
			<button class="btn ghost small" type="button" onclick={resetFilters}> Reset filter </button>
		</div>
	{:else}
		<div class="table-wrap">
			<table class="onu-table">
				<thead>
					<tr>
						{@render sortableHeader('pon', 'PON / ONU')}
						{#if showDeviceColumn}
							{@render sortableHeader('device', 'OLT')}
						{/if}
						{@render sortableHeader('name', 'Nama / Alias')}
						{@render sortableHeader('mac', 'MAC Address')}
						{@render sortableHeader('status', 'Status')}
						{@render sortableHeader('rxPower', 'Redaman Tx / Rx')}
						{@render sortableHeader('grade', 'Grade Rx')}
						{@render sortableHeader('uptime', 'Uptime / Downtime')}
						{#if showActionColumn}
							<th>Aksi</th>
						{/if}
					</tr>
				</thead>
				<tbody>
					{#each paginatedOnus as item (item.id)}
						{@const grade = gradeOf(item)}
						{@const startedAt = resolveStartedAt(item)}
						<tr>
							<td class="mono">
								<span class="chip">{item.ponPort || '-'} · #{item.onuNumber}</span>
								{#if item.distanceM}
									<div class="onu-sub">{item.distanceM} m</div>
								{/if}
							</td>
							{#if showDeviceColumn}
								<td>
									<a
										class="device-name"
										title={item.deviceName ?? `OLT #${item.deviceId}`}
										href={resolve('/devices/[id]', { id: String(item.deviceId) })}
									>
										{item.deviceName ?? `OLT #${item.deviceId}`}
									</a>
								</td>
							{/if}
							<td>
								{#if editingOnuId === item.id}
									<form
										class="alias-form"
										method="POST"
										action={aliasAction}
										use:enhance={() => {
											savingAliasId = item.id;
											return async ({ update, result }) => {
												await update();
												savingAliasId = null;
												if (result.type === 'success') {
													editingOnuId = null;
												}
											};
										}}
									>
										<input type="hidden" name="deviceId" value={item.deviceId} />
										<input type="hidden" name="onuId" value={item.id} />
										<input
											type="text"
											name="alias"
											bind:value={aliasDraft}
											maxlength="190"
											placeholder="Nama pelanggan / lokasi…"
											aria-label="Nama alias ONU"
										/>
										<button
											class="btn primary small"
											type="submit"
											disabled={savingAliasId === item.id}
										>
											{savingAliasId === item.id ? 'Menyimpan…' : 'Simpan'}
										</button>
										<button class="btn ghost small" type="button" onclick={cancelEditAlias}>
											Batal
										</button>
									</form>
								{:else}
									<div class="onu-name-cell">
										<div>
											<strong class="onu-display-name" title={item.displayName}>
												{item.displayName}
											</strong>
											{#if item.alias && item.oltName && item.alias !== item.oltName}
												<div class="onu-sub">OLT: {item.oltName}</div>
											{:else if !item.alias}
												<div class="onu-sub">Belum ada alias</div>
											{/if}
										</div>
										<button
											class="link small-link"
											type="button"
											onclick={() => startEditAlias(item)}
										>
											{item.alias ? 'Ubah alias' : 'Beri alias'}
										</button>
									</div>
								{/if}
							</td>
							<td class="mono">{item.macAddress || '—'}</td>
							<td>
								{#if item.archivedAt}
									<div class="onu-duration">
										<span class="status unknown">Diarsipkan</span>
										<span class="onu-sub" title={formatDateTime(item.archivedAt)}>
											{item.archiveReason === 'manual' ? 'Manual' : 'Otomatis'} · {formatShortDateTime(
												item.archivedAt
											)}
										</span>
									</div>
								{:else}
									<span class={`status ${item.status}`}>{statusLabel(item.status)}</span>
								{/if}
							</td>
							<td class="mono">
								{#if item.status === 'online'}
									<div class="onu-power">
										<span>Tx: {formatDbm(item.txPowerDbm)}</span>
										<span class={rxSignalClass(item.rxPowerDbm)}>
											Rx: {formatDbm(item.rxPowerDbm)}
										</span>
									</div>
								{:else}
									<span class="onu-sub">—</span>
								{/if}
							</td>
							<td>
								{#if grade}
									<span class={`rx-grade grade-${grade.toLowerCase()}`}>
										<strong>{grade}</strong> · {rxGradeLabel(grade)}
									</span>
								{:else}
									<span class="onu-sub">—</span>
								{/if}
							</td>
							<td class="mono">
								{#if item.status === 'online'}
									<div class="onu-duration">
										<span class="duration-up">Up: {formatDurationSeconds(item.uptimeSeconds)}</span>
										{#if startedAt}
											<span class="onu-sub" title={formatDateTime(startedAt)}>
												Mulai: {formatShortDateTime(startedAt)} WIB
											</span>
										{/if}
										{#if item.lastDowntimeSeconds !== null}
											<span
												class="onu-sub"
												title={item.lastOfflineAt ? formatDateTime(item.lastOfflineAt) : undefined}
											>
												Down lalu: {formatDurationSeconds(item.lastDowntimeSeconds)}{item.lastOfflineAt
													? ` (${formatShortDateTime(item.lastOfflineAt)})`
													: ''}
											</span>
										{:else if item.lastOfflineAt}
											<span class="onu-sub" title={formatDateTime(item.lastOfflineAt)}>
												Offline lalu: {formatShortDateTime(item.lastOfflineAt)} WIB
											</span>
										{/if}
									</div>
								{:else if item.status === 'offline'}
									<div class="onu-duration">
										<span class="duration-down">
											Down: {formatDurationSeconds(item.downtimeSeconds)}
										</span>
										{#if startedAt}
											<span class="onu-sub" title={formatDateTime(startedAt)}>
												Mulai: {formatShortDateTime(startedAt)} WIB
											</span>
										{/if}
										{#if item.lastOnlineAt}
											<span class="onu-sub" title={formatDateTime(item.lastOnlineAt)}>
												Online lalu: {formatShortDateTime(item.lastOnlineAt)} WIB
											</span>
										{/if}
									</div>
								{:else}
									<span class="onu-sub">—</span>
								{/if}
							</td>
							{#if showActionColumn}
								<td>
									<div class="row-actions">
										{#if item.archivedAt}
											{#if canManageOnus}
												<form
													method="POST"
													action={restoreAction}
													use:enhance={() => {
														busyOnuId = item.id;
														return async ({ update }) => {
															await update();
															busyOnuId = null;
														};
													}}
												>
													<input type="hidden" name="deviceId" value={item.deviceId} />
													<input type="hidden" name="onuId" value={item.id} />
													<button
														class="btn small ghost"
														type="submit"
														disabled={busyOnuId === item.id}
													>
														{busyOnuId === item.id ? 'Memulihkan…' : 'Pulihkan'}
													</button>
												</form>
											{/if}
										{:else}
											{#if canManageTasks}
												<a class="btn small ghost" href="{resolve('/tasks')}{onuTaskQuery(item)}">
													+ Tugas
												</a>
											{/if}
											{#if canManageOnus && item.status === 'offline'}
												<form
													method="POST"
													action={archiveAction}
													onsubmit={(event) => {
														if (
															!window.confirm(
																`Arsipkan ONU "${item.displayName}"? ONU ini tidak akan dihitung di daftar aktif maupun Laporan NOC sampai kembali online atau dipulihkan.`
															)
														) {
															event.preventDefault();
														}
													}}
													use:enhance={() => {
														busyOnuId = item.id;
														return async ({ update }) => {
															await update();
															busyOnuId = null;
														};
													}}
												>
													<input type="hidden" name="deviceId" value={item.deviceId} />
													<input type="hidden" name="onuId" value={item.id} />
													<button
														class="btn small ghost"
														type="submit"
														disabled={busyOnuId === item.id}
													>
														{busyOnuId === item.id ? 'Mengarsipkan…' : 'Arsipkan'}
													</button>
												</form>
											{/if}
										{/if}
									</div>
								</td>
							{/if}
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
		<TablePagination
			totalItems={sortedOnus.length}
			bind:page
			bind:pageSize
			itemLabel="ONU"
		/>
	{/if}
</section>
