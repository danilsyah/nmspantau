<script lang="ts">
	import type {
		Device,
		NocTask,
		NocTaskAssignee,
		NocTaskCategory,
		NocTaskPrefill,
		NocTaskPriority,
		NocTaskStatus
	} from '#lib/types';

	interface Props {
		open: boolean;
		task: NocTask | null;
		prefill: NocTaskPrefill | null;
		devices: Pick<Device, 'id' | 'name'>[];
		assignees: NocTaskAssignee[];
		onClose: () => void;
	}

	let { open, task, prefill, devices, assignees, onClose }: Props = $props();

	let title = $state('');
	let description = $state('');
	let status = $state<NocTaskStatus>('todo');
	let priority = $state<NocTaskPriority>('medium');
	let category = $state<NocTaskCategory>('outage');
	let deviceId = $state('');
	let subjectName = $state('');
	let assigneeId = $state('');
	let dueAt = $state('');
	let resolutionNote = $state('');

	const statusOptions: { value: NocTaskStatus; label: string }[] = [
		{ value: 'backlog', label: 'Backlog' },
		{ value: 'todo', label: 'Todo' },
		{ value: 'in_progress', label: 'In Progress' },
		{ value: 'done', label: 'Done' }
	];

	const priorityOptions: { value: NocTaskPriority; label: string }[] = [
		{ value: 'low', label: 'Rendah' },
		{ value: 'medium', label: 'Sedang' },
		{ value: 'high', label: 'Tinggi' },
		{ value: 'critical', label: 'Kritis' }
	];

	const categoryOptions: { value: NocTaskCategory; label: string }[] = [
		{ value: 'outage', label: 'Gangguan' },
		{ value: 'optical', label: 'Redaman' },
		{ value: 'maintenance', label: 'Perawatan' },
		{ value: 'installation', label: 'Instalasi' },
		{ value: 'other', label: 'Lainnya' }
	];

	function toJakartaDatetimeLocal(iso: string | null): string {
		if (!iso) return '';
		const d = new Date(iso);
		if (Number.isNaN(d.getTime())) return '';
		const wib = new Date(d.getTime() + 7 * 3600_000);
		return wib.toISOString().slice(0, 16);
	}

	$effect(() => {
		if (!open) return;
		if (task) {
			title = task.title;
			description = task.description;
			status = task.status;
			priority = task.priority;
			category = task.category;
			deviceId = task.deviceId ? String(task.deviceId) : '';
			subjectName = task.subjectName;
			assigneeId = task.assigneeId ? String(task.assigneeId) : '';
			dueAt = toJakartaDatetimeLocal(task.dueAt);
			resolutionNote = task.resolutionNote;
		} else {
			title = prefill?.title ?? '';
			description = prefill?.description ?? '';
			status = 'todo';
			priority = prefill?.priority ?? 'medium';
			category = prefill?.category ?? 'outage';
			deviceId = prefill?.deviceId ? String(prefill.deviceId) : '';
			subjectName = prefill?.subjectName ?? '';
			assigneeId = '';
			dueAt = '';
			resolutionNote = '';
		}
	});

	function handleKeydown(event: KeyboardEvent) {
		if (open && event.key === 'Escape') {
			onClose();
		}
	}

	function handleBackdropClick(event: MouseEvent) {
		if (event.target === event.currentTarget) {
			onClose();
		}
	}

	const showResolutionField = $derived(task !== null || status === 'done');
</script>

<svelte:window onkeydown={handleKeydown} />

{#if open}
	<!-- svelte-ignore a11y_click_events_have_key_events -->
	<div
		class="task-modal-backdrop"
		role="dialog"
		aria-modal="true"
		aria-labelledby="task-modal-title"
		tabindex="-1"
		onclick={handleBackdropClick}
	>
		<div class="task-modal">
			<div class="task-modal-head">
				<div class="task-modal-title-group">
					<span class="task-modal-icon" aria-hidden="true">
						<svg
							width="18"
							height="18"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
							stroke-linecap="round"
							stroke-linejoin="round"
						>
							<path d="M9 11l3 3L22 4" />
							<path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11" />
						</svg>
					</span>
					<div>
						<h2 id="task-modal-title">{task ? 'Edit Tugas NOC' : 'Tambah Tugas NOC'}</h2>
						<p class="task-modal-subtitle">
							{task
								? 'Perbarui progres, penugasan PIC, atau catatan penyelesaian tugas.'
								: 'Buat tiket tindak lanjut operasional untuk tim NOC.'}
						</p>
					</div>
				</div>
				<button
					class="task-modal-close"
					type="button"
					aria-label="Tutup form"
					onclick={onClose}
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

			<form
				class="task-modal-form"
				method="POST"
				action={task ? '?/update' : '?/create'}
			>
				{#if task}
					<input type="hidden" name="id" value={task.id} />
				{/if}

				<div class="task-modal-body">
					<div class="task-form-section">
						<div class="field">
							<label for="task-title">
								Judul Tugas <span class="task-req" aria-hidden="true">*</span>
							</label>
							<input
								id="task-title"
								name="title"
								type="text"
								required
								minlength="3"
								maxlength="180"
								placeholder="Contoh: Cek redaman tinggi OLT-E-CDATA-01 ONU #6"
								bind:value={title}
							/>
						</div>

						<div class="field">
							<label for="task-desc">
								Deskripsi / Instruksi <span class="task-opt">(opsional)</span>
							</label>
							<textarea
								id="task-desc"
								name="description"
								rows="3"
								placeholder="Detail lokasi ODP, indikasi gangguan, atau langkah pengecekan…"
								bind:value={description}
							></textarea>
						</div>
					</div>

					<div class="task-form-section">
						<p class="task-form-section-title">Klasifikasi &amp; Penugasan</p>

						<div class="field">
							<span class="field-label">Prioritas</span>
							<input type="hidden" name="priority" value={priority} />
							<div class="priority-picker" role="radiogroup" aria-label="Pilih prioritas tugas">
								{#each priorityOptions as opt (opt.value)}
									<button
										type="button"
										role="radio"
										aria-checked={priority === opt.value}
										class={`priority-pill ${opt.value}`}
										class:active={priority === opt.value}
										onclick={() => (priority = opt.value)}
									>
										<span class="priority-pill-dot" aria-hidden="true"></span>
										{opt.label}
									</button>
								{/each}
							</div>
						</div>

						<div class="field-row">
							<div class="field">
								<label for="task-status">Status Kolom</label>
								<select id="task-status" name="status" bind:value={status}>
									{#each statusOptions as opt (opt.value)}
										<option value={opt.value}>{opt.label}</option>
									{/each}
								</select>
							</div>
							<div class="field">
								<label for="task-category">Kategori</label>
								<select id="task-category" name="category" bind:value={category}>
									{#each categoryOptions as opt (opt.value)}
										<option value={opt.value}>{opt.label}</option>
									{/each}
								</select>
							</div>
						</div>

						<div class="field-row">
							<div class="field">
								<label for="task-assignee">PIC / Teknisi NOC</label>
								<select id="task-assignee" name="assigneeId" bind:value={assigneeId}>
									<option value="">Belum ditugaskan</option>
									{#each assignees as user (user.id)}
										<option value={String(user.id)}>
											{user.name}{user.roleName ? ` (${user.roleName})` : ''}
										</option>
									{/each}
								</select>
							</div>
							<div class="field">
								<label for="task-due">
									Tenggat Waktu <span class="task-opt">(WIB)</span>
								</label>
								<input id="task-due" name="dueAt" type="datetime-local" bind:value={dueAt} />
							</div>
						</div>
					</div>

					<div class="task-form-box">
						<p class="task-form-section-title">Konteks Perangkat &amp; Pelanggan</p>
						<div class="field-row">
							<div class="field">
								<label for="task-device">
									Perangkat Terkait <span class="task-opt">(opsional)</span>
								</label>
								<select id="task-device" name="deviceId" bind:value={deviceId}>
									<option value="">Tanpa perangkat</option>
									{#each devices as dev (dev.id)}
										<option value={String(dev.id)}>{dev.name}</option>
									{/each}
								</select>
							</div>
							<div class="field">
								<label for="task-subject">
									Subjek / ONU / PPPoE <span class="task-opt">(opsional)</span>
								</label>
								<input
									id="task-subject"
									name="subjectName"
									type="text"
									maxlength="190"
									placeholder="Contoh: epon 0/1/2 · ONU #6"
									bind:value={subjectName}
								/>
							</div>
						</div>
					</div>

					{#if showResolutionField}
						<div class="task-form-section">
							<div class="field">
								<label for="task-resolution">
									Catatan Penyelesaian <span class="task-opt">(opsional)</span>
								</label>
								<textarea
									id="task-resolution"
									name="resolutionNote"
									rows="2"
									placeholder="Tindakan perbaikan yang telah dilakukan saat tugas selesai…"
									bind:value={resolutionNote}
								></textarea>
							</div>
						</div>
					{/if}
				</div>

				<div class="task-modal-foot">
					<div>
						{#if task}
							<button
								class="btn danger ghost-danger"
								type="submit"
								formaction="?/delete"
								onclick={(e) => {
									if (task && !window.confirm(`Hapus tugas "${task.title}"?`)) {
										e.preventDefault();
									}
								}}
							>
								Hapus Tugas
							</button>
						{/if}
					</div>
					<div class="task-modal-foot-actions">
						<button class="btn ghost" type="button" onclick={onClose}>Batal</button>
						<button class="btn primary" type="submit">
							{task ? 'Simpan Perubahan' : 'Buat Tugas'}
						</button>
					</div>
				</div>
			</form>
		</div>
	</div>
{/if}
