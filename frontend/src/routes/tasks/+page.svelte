<script lang="ts">
	import { onMount } from 'svelte';
	import { refreshAll } from '$app/navigation';
	import '#lib/styles/tasks.css';
	import StatGrid from '#lib/components/StatGrid.svelte';
	import TablePagination from '#lib/components/TablePagination.svelte';
	import TaskFormModal from '#lib/components/TaskFormModal.svelte';
	import { formatDateTime, formatShortDateTime } from '#lib/format';
	import {
		TASK_CATEGORY_LABELS,
		TASK_PRIORITY_LABELS,
		TASK_STATUS_LABELS,
		type NocTask,
		type NocTaskCategory,
		type NocTaskPrefill,
		type NocTaskPriority,
		type NocTaskStatus
	} from '#lib/types';
	import type { ActionData, PageData } from './$types';

	let { data, form }: { data: PageData; form: ActionData } = $props();

	const canManage = $derived((data.permissions ?? []).includes('tasks.manage'));

	let localTasks = $derived<NocTask[]>(data.tasks);
	let viewMode = $state<'kanban' | 'table'>('kanban');
	let search = $state('');
	let priorityFilter = $state<'all' | NocTaskPriority>('all');
	let categoryFilter = $state<'all' | NocTaskCategory>('all');
	let assigneeFilter = $state<string>('all');
	let page = $state(1);
	let pageSize = $state(20);

	let dragTaskId = $state<number | null>(null);
	let dropTarget = $state<NocTaskStatus | null>(null);
	let moveError = $state<string | null>(null);

	// Modal state (Create / Edit)
	let modalOpen = $state(false);
	let editingTask = $state<NocTask | null>(null);
	let modalPrefill = $state<NocTaskPrefill | null>(null);

	// Resolution prompt modal when moving a task into Done via drag-and-drop
	let donePromptTask = $state<NocTask | null>(null);
	let donePromptNote = $state('');

	const columns: { status: NocTaskStatus; label: string }[] = [
		{ status: 'backlog', label: 'Backlog' },
		{ status: 'todo', label: 'Todo' },
		{ status: 'in_progress', label: 'In Progress' },
		{ status: 'done', label: 'Done' }
	];

	function openCreateModal(prefill?: PageData['prefill']) {
		editingTask = null;
		modalPrefill = prefill ?? null;
		modalOpen = true;
	}

	function openEditModal(task: NocTask) {
		editingTask = task;
		modalPrefill = null;
		modalOpen = true;
	}

	function closeTaskModal() {
		modalOpen = false;
	}

	onMount(() => {
		if (data.prefill && canManage) {
			openCreateModal(data.prefill);
		}
	});

	const filteredTasks = $derived.by(() => {
		const term = search.trim().toLowerCase();
		return localTasks.filter((t) => {
			if (priorityFilter !== 'all' && t.priority !== priorityFilter) return false;
			if (categoryFilter !== 'all' && t.category !== categoryFilter) return false;
			if (assigneeFilter === 'unassigned' && t.assigneeId !== null) return false;
			if (
				assigneeFilter !== 'all' &&
				assigneeFilter !== 'unassigned' &&
				String(t.assigneeId ?? '') !== assigneeFilter
			) {
				return false;
			}
			if (term === '') return true;
			return (
				t.title.toLowerCase().includes(term) ||
				t.description.toLowerCase().includes(term) ||
				t.deviceName.toLowerCase().includes(term) ||
				t.subjectName.toLowerCase().includes(term) ||
				t.assigneeName.toLowerCase().includes(term)
			);
		});
	});

	const computedSummary = $derived.by(() => {
		const total = localTasks.length;
		let done = 0;
		let overdue = 0;
		let inProgress = 0;
		for (const t of localTasks) {
			if (t.status === 'done') done++;
			if (t.status === 'in_progress') inProgress++;
			if (t.overdue) overdue++;
		}
		return { total, active: total - done, inProgress, done, overdue };
	});

	const totalPages = $derived(Math.max(1, Math.ceil(filteredTasks.length / pageSize)));
	const currentPage = $derived(Math.min(Math.max(1, page), totalPages));
	const paginatedTasks = $derived(
		filteredTasks.slice((currentPage - 1) * pageSize, currentPage * pageSize)
	);

	$effect(() => {
		void [search, priorityFilter, categoryFilter, assigneeFilter];
		page = 1;
	});

	function tasksInColumn(status: NocTaskStatus): NocTask[] {
		return filteredTasks.filter((t) => t.status === status);
	}

	async function persistMove(task: NocTask, nextStatus: NocTaskStatus, resolutionNote?: string) {
		moveError = null;
		const previous = localTasks;
		localTasks = localTasks.map((t) =>
			t.id === task.id
				? {
						...t,
						status: nextStatus,
						overdue: nextStatus === 'done' ? false : t.overdue,
						resolutionNote: resolutionNote !== undefined ? resolutionNote : t.resolutionNote
					}
				: t
		);

		try {
			const res = await fetch(`/api/tasks/${task.id}/move`, {
				method: 'PATCH',
				headers: { 'content-type': 'application/json' },
				body: JSON.stringify({ status: nextStatus, resolutionNote })
			});
			if (!res.ok) {
				const body = (await res.json().catch(() => null)) as {
					error?: { message?: string };
				} | null;
				throw new Error(body?.error?.message ?? 'Gagal memindahkan tugas.');
			}
			await refreshAll();
		} catch (err) {
			localTasks = previous;
			moveError = err instanceof Error ? err.message : 'Gagal memindahkan tugas.';
		}
	}

	function requestMove(task: NocTask, nextStatus: NocTaskStatus) {
		if (!canManage || task.status === nextStatus) return;
		if (nextStatus === 'done' && !task.resolutionNote) {
			donePromptTask = task;
			donePromptNote = '';
			return;
		}
		void persistMove(task, nextStatus);
	}

	function confirmDoneMove() {
		if (!donePromptTask) return;
		const task = donePromptTask;
		const note = donePromptNote.trim();
		donePromptTask = null;
		donePromptNote = '';
		void persistMove(task, 'done', note);
	}

	function onDragStart(event: DragEvent, task: NocTask) {
		if (!canManage) return;
		dragTaskId = task.id;
		event.dataTransfer?.setData('text/plain', String(task.id));
		if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move';
	}

	function onDragOver(event: DragEvent, status: NocTaskStatus) {
		if (!canManage || dragTaskId === null) return;
		event.preventDefault();
		dropTarget = status;
	}

	function onDrop(event: DragEvent, status: NocTaskStatus) {
		event.preventDefault();
		const id = dragTaskId ?? Number(event.dataTransfer?.getData('text/plain'));
		dragTaskId = null;
		dropTarget = null;
		const task = localTasks.find((t) => t.id === id);
		if (task) requestMove(task, status);
	}

	function confirmDelete(event: SubmitEvent, title: string) {
		if (!window.confirm(`Hapus tugas "${title}"?`)) {
			event.preventDefault();
		}
	}
</script>

<svelte:head>
	<title>Tugas NOC · {data.appName} NMS</title>
</svelte:head>

<div class="page-header">
	<div>
		<p class="eyebrow">Monitoring · Operasional NOC</p>
		<h1>Tugas NOC</h1>
		<p class="muted">
			Kelola tindak lanjut gangguan jaringan, perbaikan redaman optik, perawatan berkala, dan
			instalasi pada board Kanban.
		</p>
	</div>
	<div class="onu-head-actions">
		<div class="filter-tabs" role="group" aria-label="Pilih mode tampilan tugas">
			<button
				type="button"
				class:active={viewMode === 'kanban'}
				onclick={() => (viewMode = 'kanban')}
			>
				Board Kanban
			</button>
			<button
				type="button"
				class:active={viewMode === 'table'}
				onclick={() => (viewMode = 'table')}
			>
				Daftar Tabel
			</button>
		</div>
		{#if canManage}
			<button class="btn primary" type="button" onclick={() => openCreateModal()}>
				+ Tambah Tugas
			</button>
		{/if}
	</div>
</div>

{#if data.apiError}
	<div class="banner danger" role="alert">{data.apiError}</div>
{/if}
{#if form?.error}
	<div class="banner danger" role="alert">{form.error}</div>
{/if}
{#if moveError}
	<div class="banner danger" role="alert">{moveError}</div>
{/if}
{#if form?.notice}
	<div class="banner success" role="status">{form.notice}</div>
{/if}

<StatGrid
	label="Ringkasan tugas NOC"
	items={[
		{
			label: 'Total Tugas',
			value: computedSummary.total,
			hint: 'Seluruh status pada board',
			tone: 'primary'
		},
		{
			label: 'Aktif / Berjalan',
			value: computedSummary.active,
			hint: `${computedSummary.inProgress} sedang dikerjakan (In Progress)`,
			tone: 'warning'
		},
		{
			label: 'Lewat Tenggat',
			value: computedSummary.overdue,
			hint: 'Tugas belum selesai melewati due date',
			tone: computedSummary.overdue > 0 ? 'danger' : 'neutral'
		},
		{
			label: 'Selesai (Done)',
			value: computedSummary.done,
			hint: 'Tersimpan di rekap Laporan NOC',
			tone: 'success'
		}
	]}
/>

<section class="card">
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
				placeholder="Cari judul tugas, perangkat, subjek, atau PIC…"
				aria-label="Cari tugas NOC"
				bind:value={search}
			/>
		</label>

		<select class="pon-select" aria-label="Filter prioritas" bind:value={priorityFilter}>
			<option value="all">Semua prioritas</option>
			<option value="critical">Kritis</option>
			<option value="high">Tinggi</option>
			<option value="medium">Sedang</option>
			<option value="low">Rendah</option>
		</select>

		<select class="pon-select" aria-label="Filter kategori" bind:value={categoryFilter}>
			<option value="all">Semua kategori</option>
			<option value="outage">Gangguan</option>
			<option value="optical">Redaman</option>
			<option value="maintenance">Perawatan</option>
			<option value="installation">Instalasi</option>
			<option value="other">Lainnya</option>
		</select>

		<select class="pon-select" aria-label="Filter PIC" bind:value={assigneeFilter}>
			<option value="all">Semua PIC</option>
			<option value="unassigned">Belum ditugaskan</option>
			{#each data.assignees as user (user.id)}
				<option value={String(user.id)}>{user.name}</option>
			{/each}
		</select>
	</div>

	{#if viewMode === 'kanban'}
		<div style="padding: 16px;">
			<div class="kanban-board">
				{#each columns as col (col.status)}
					{@const colTasks = tasksInColumn(col.status)}
					<div
						class="kanban-col"
						class:drop-active={dropTarget === col.status}
						role="region"
						aria-label={`Kolom ${col.label}`}
						ondragover={(e) => onDragOver(e, col.status)}
						ondragleave={() => {
							if (dropTarget === col.status) dropTarget = null;
						}}
						ondrop={(e) => onDrop(e, col.status)}
					>
						<div class="kanban-col-head">
							<span class="kanban-col-title">
								<span class={`kanban-dot ${col.status}`} aria-hidden="true"></span>
								{col.label}
							</span>
							<span class="chip">{colTasks.length}</span>
						</div>

						<div class="kanban-list">
							{#if colTasks.length === 0}
								<div class="kanban-empty">
									{canManage ? 'Seret kartu ke sini atau tambah tugas' : 'Belum ada tugas'}
								</div>
							{:else}
								{#each colTasks as task (task.id)}
									<article
										class="task-card"
										class:dragging={dragTaskId === task.id}
										class:overdue={task.overdue}
										draggable={canManage}
										ondragstart={(e) => onDragStart(e, task)}
										ondragend={() => {
											dragTaskId = null;
											dropTarget = null;
										}}
									>
										<div class="task-card-top">
											<span class={`task-priority ${task.priority}`}>
												{TASK_PRIORITY_LABELS[task.priority]}
											</span>
											<span class="task-cat-chip">{TASK_CATEGORY_LABELS[task.category]}</span>
											{#if task.overdue}
												<span class="task-priority critical">Lewat tenggat</span>
											{/if}
										</div>

										<h3 class="task-title">{task.title}</h3>
										{#if task.description}
											<p class="task-desc">{task.description}</p>
										{/if}

										{#if task.deviceName || task.subjectName}
											<div class="task-target">
												{#if task.deviceName}
													<strong>{task.deviceName}</strong>
												{/if}
												{#if task.subjectName}
													<span class="mono">{task.subjectName}</span>
												{/if}
											</div>
										{/if}

										{#if task.resolutionNote}
											<div class="task-resolution">✓ {task.resolutionNote}</div>
										{/if}

										<div class="task-meta">
											<span>PIC: <strong>{task.assigneeName || '—'}</strong></span>
											{#if task.dueAt}
												<span class="task-due mono" class:overdue={task.overdue}>
													{formatShortDateTime(task.dueAt)} WIB
												</span>
											{/if}
										</div>

										{#if canManage}
											<div class="task-card-actions">
												<select
													class="pon-select task-quick-select"
													aria-label={`Pindahkan status ${task.title}`}
													value={task.status}
													onchange={(e) =>
														requestMove(task, e.currentTarget.value as NocTaskStatus)}
												>
													{#each columns as opt (opt.status)}
														<option value={opt.status}>{opt.label}</option>
													{/each}
												</select>
												<button
													class="btn small ghost"
													type="button"
													onclick={() => openEditModal(task)}
												>
													Edit
												</button>
											</div>
										{/if}
									</article>
								{/each}
							{/if}
						</div>
					</div>
				{/each}
			</div>
		</div>
	{:else if filteredTasks.length === 0}
		<div class="empty">
			<h3>Belum ada tugas yang cocok</h3>
			<p>Tambah tugas baru atau ubah filter pencarian untuk melihat daftar tugas NOC.</p>
		</div>
	{:else}
		<div class="table-wrap">
			<table class="data-table">
				<thead>
					<tr>
						<th>Tugas</th>
						<th>Status</th>
						<th>Prioritas &amp; Kategori</th>
						<th>Perangkat / Subjek</th>
						<th>PIC</th>
						<th>Tenggat</th>
						{#if canManage}
							<th>Aksi</th>
						{/if}
					</tr>
				</thead>
				<tbody>
					{#each paginatedTasks as task (task.id)}
						<tr>
							<td>
								<div class="onu-duration">
									<strong>{task.title}</strong>
									{#if task.resolutionNote}
										<span class="onu-sub">✓ {task.resolutionNote}</span>
									{/if}
								</div>
							</td>
							<td>
								{#if canManage}
									<select
										class="pon-select task-quick-select"
										value={task.status}
										aria-label={`Status ${task.title}`}
										onchange={(e) => requestMove(task, e.currentTarget.value as NocTaskStatus)}
									>
										{#each columns as opt (opt.status)}
											<option value={opt.status}>{opt.label}</option>
										{/each}
									</select>
								{:else}
									<span class="chip">{TASK_STATUS_LABELS[task.status]}</span>
								{/if}
							</td>
							<td>
								<div class="task-card-top">
									<span class={`task-priority ${task.priority}`}>
										{TASK_PRIORITY_LABELS[task.priority]}
									</span>
									<span class="task-cat-chip">{TASK_CATEGORY_LABELS[task.category]}</span>
								</div>
							</td>
							<td>
								<div class="onu-duration">
									<span>{task.deviceName || '—'}</span>
									{#if task.subjectName}
										<span class="onu-sub mono">{task.subjectName}</span>
									{/if}
								</div>
							</td>
							<td>{task.assigneeName || '—'}</td>
							<td class="mono">
								{#if task.dueAt}
									<span
										class="task-due"
										class:overdue={task.overdue}
										title={formatDateTime(task.dueAt)}
									>
										{formatShortDateTime(task.dueAt)} WIB
									</span>
								{:else}
									—
								{/if}
							</td>
							{#if canManage}
								<td>
									<div class="row-actions">
										<button
											class="btn small ghost"
											type="button"
											onclick={() => openEditModal(task)}
										>
											Edit
										</button>
										<form
											method="POST"
											action="?/delete"
											onsubmit={(e) => confirmDelete(e, task.title)}
										>
											<input type="hidden" name="id" value={task.id} />
											<button class="btn small danger" type="submit">Hapus</button>
										</form>
									</div>
								</td>
							{/if}
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
		<TablePagination
			totalItems={filteredTasks.length}
			bind:page
			bind:pageSize
			itemLabel="tugas"
		/>
	{/if}
</section>

{#if canManage}
	<TaskFormModal
		open={modalOpen}
		task={editingTask}
		prefill={modalPrefill}
		devices={data.devices}
		assignees={data.assignees}
		onClose={closeTaskModal}
	/>
{/if}

{#if donePromptTask}
	<!-- svelte-ignore a11y_click_events_have_key_events -->
	<div
		class="task-modal-backdrop"
		role="dialog"
		aria-modal="true"
		aria-labelledby="done-modal-title"
		tabindex="-1"
		onclick={(e) => {
			if (e.target === e.currentTarget) donePromptTask = null;
		}}
	>
		<div class="task-modal compact">
			<div class="task-modal-head">
				<div class="task-modal-title-group">
					<span class="task-modal-icon success" aria-hidden="true">
						<svg
							width="18"
							height="18"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2.2"
							stroke-linecap="round"
							stroke-linejoin="round"
						>
							<path d="M20 6L9 17l-5-5" />
						</svg>
					</span>
					<div>
						<h2 id="done-modal-title">Selesaikan Tugas</h2>
						<p class="task-modal-subtitle">
							Catat ringkasan tindakan sebelum memindahkan tugas ke kolom Done.
						</p>
					</div>
				</div>
				<button
					class="task-modal-close"
					type="button"
					aria-label="Tutup dialog"
					onclick={() => (donePromptTask = null)}
				>
					<svg
						width="18"
						height="18"
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="2"
						stroke-linecap="round"
					>
						<path d="M18 6L6 18M6 6l12 12" />
					</svg>
				</button>
			</div>

			<div class="task-modal-body">
				<p class="task-done-summary">
					Tugas: <strong>{donePromptTask.title}</strong>
				</p>
				<div class="field">
					<label for="done-note">
						Catatan Penyelesaian <span class="task-opt">(opsional)</span>
					</label>
					<textarea
						id="done-note"
						rows="3"
						placeholder="Contoh: Splice ulang patchcord di ODP-03, redaman turun ke -19.2 dBm."
						bind:value={donePromptNote}
					></textarea>
				</div>
			</div>

			<div class="task-modal-foot">
				<div class="task-modal-foot-actions">
					<button class="btn ghost" type="button" onclick={() => (donePromptTask = null)}>
						Batal
					</button>
					<button class="btn primary" type="button" onclick={confirmDoneMove}>
						Tandai Selesai
					</button>
				</div>
			</div>
		</div>
	</div>
{/if}
