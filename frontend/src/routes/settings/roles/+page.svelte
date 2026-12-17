<script lang="ts">
	import { resolve } from '$app/paths';
	import type { PermissionItem, Role } from '#lib/types';
	import type { ActionData, PageData } from './$types';

	type RoleFormValues = {
		name: string;
		description: string;
		permissions: string[];
	};

	type PermissionGroup = {
		name: string;
		items: PermissionItem[];
	};

	const emptyValues: RoleFormValues = {
		name: '',
		description: '',
		permissions: []
	};

	let { data, form }: { data: PageData; form: ActionData } = $props();

	const roles = $derived(data.roles);
	const editTarget = $derived(data.editRole);
	const isEditMode = $derived(Boolean(editTarget || (form?.mode === 'update' && form.editId > 0)));
	const activeEditId = $derived(form?.mode === 'update' ? form.editId : (editTarget?.id ?? 0));
	const editingAdmin = $derived(editTarget?.slug === 'admin' && activeEditId > 0);

	const values = $derived.by<RoleFormValues>(() => {
		if (form?.mode === 'update' && form.editId > 0) return form.values;
		if (form?.mode === 'create' && !editTarget) return form.values;
		if (editTarget) {
			return {
				name: editTarget.name,
				description: editTarget.description,
				permissions: [...editTarget.permissions]
			};
		}
		return emptyValues;
	});

	const fields = $derived(form?.fields ?? {});
	const action = $derived(isEditMode ? '?/update' : '?/create');

	const groups = $derived.by<PermissionGroup[]>(() => {
		const result: PermissionGroup[] = [];
		for (const permission of data.permissions) {
			const existing = result.find((group) => group.name === permission.group);
			if (existing) {
				existing.items.push(permission);
			} else {
				result.push({ name: permission.group, items: [permission] });
			}
		}
		return result;
	});

	const permissionNames = $derived.by<Record<string, string>>(() => {
		const names: Record<string, string> = {};
		for (const permission of data.permissions) {
			names[permission.code] = permission.name;
		}
		return names;
	});

	function permissionLabel(code: string): string {
		return permissionNames[code] ?? code;
	}

	function previewPermissions(role: Role): string[] {
		return role.permissions.slice(0, 3).map(permissionLabel);
	}

	function confirmDelete(event: SubmitEvent, role: Role) {
		if (!window.confirm(`Hapus peran "${role.name}"? Tindakan ini tidak dapat dibatalkan.`)) {
			event.preventDefault();
		}
	}

	function cancelEdit() {
		window.location.href = resolve('/settings/roles');
	}
</script>

<svelte:head>
	<title>Peran &amp; Hak Akses · {data.appName} NMS</title>
</svelte:head>

<div class="page-header">
	<div>
		<p class="eyebrow">Pengaturan · RBAC</p>
		<h1>Peran &amp; Hak Akses</h1>
		<p class="muted">
			Atur peran dan izin granular untuk mengendalikan menu serta aksi yang dapat dilakukan setiap
			pengguna.
		</p>
	</div>
	{#if data.canManage && isEditMode}
		<a class="btn ghost" href={resolve('/settings/roles')}>+ Peran baru</a>
	{/if}
</div>

{#if data.notice}
	<div class="banner success" role="status">{data.notice}</div>
{/if}
{#if data.apiError}
	<div class="banner danger" role="alert">{data.apiError}</div>
{/if}
{#if form?.error}
	<div class="banner danger" role="alert">{form.error}</div>
{/if}

{#if data.canManage}
	<section class="card rbac-form-card" id="role-form">
		<div class="card-head">
			<div>
				<h2 class="card-title">
					{isEditMode ? 'Ubah Peran & Hak Akses' : 'Buat Peran Baru'}
				</h2>
				<p class="card-subtitle">
					{isEditMode
						? 'Perubahan hak akses langsung berlaku untuk pengguna dengan peran ini pada permintaan berikutnya.'
						: 'Pilih minimal satu hak akses. Peran baru dapat langsung ditetapkan ke pengguna.'}
				</p>
			</div>
			{#if isEditMode}
				<span class="chip">Mode ubah</span>
			{/if}
		</div>

		{#if editingAdmin}
			<div class="settings-form">
				<div class="banner info" role="status">
					Peran <strong>Administrator</strong> adalah peran bawaan sistem yang dilindungi. Peran ini selalu
					memiliki seluruh hak akses dan tidak dapat diubah atau dihapus.
				</div>
				<div class="form-actions">
					<a class="btn primary" href={resolve('/settings/roles')}>Buat peran lain</a>
				</div>
			</div>
		{:else}
			<form class="settings-form" method="POST" {action}>
				{#if isEditMode}
					<input type="hidden" name="id" value={activeEditId} />
				{/if}

				<div class="field" class:has-error={Boolean(fields.name)}>
					<label for="role-name">Nama peran</label>
					<input
						id="role-name"
						name="name"
						value={values.name}
						placeholder="Contoh: Teknisi Lapangan"
						minlength="2"
						maxlength="80"
						autocomplete="off"
						required
					/>
					{#if fields.name}
						<p class="field-error">{fields.name}</p>
					{:else}
						<p class="field-hint">Nama peran harus unik dan mudah dikenali.</p>
					{/if}
				</div>

				<div class="field">
					<label for="role-description">Deskripsi (opsional)</label>
					<input
						id="role-description"
						name="description"
						value={values.description}
						placeholder="Ringkasan tanggung jawab peran ini"
						maxlength="255"
						autocomplete="off"
					/>
				</div>

				<div class="field" class:has-error={Boolean(fields.permissions)}>
					<span class="field-label">Hak akses</span>
					{#if fields.permissions}
						<p class="field-error">{fields.permissions}</p>
					{/if}

					{#if groups.length === 0}
						<p class="field-hint">Daftar hak akses belum tersedia.</p>
					{:else}
						<div class="permission-groups">
							{#each groups as group (group.name)}
								<fieldset class="permission-group">
									<legend>{group.name}</legend>
									<div class="permission-grid">
										{#each group.items as permission (permission.code)}
											<label class="permission-option">
												<input
													type="checkbox"
													name="permissions"
													value={permission.code}
													checked={values.permissions.includes(permission.code)}
												/>
												<span class="permission-copy">
													<span class="permission-head">
														<strong>{permission.name}</strong>
														<span class="mono permission-code">{permission.code}</span>
													</span>
													<span class="permission-desc">{permission.description}</span>
												</span>
											</label>
										{/each}
									</div>
								</fieldset>
							{/each}
						</div>
					{/if}
				</div>

				<div class="form-actions">
					<button class="btn primary" type="submit">
						{isEditMode ? 'Simpan perubahan' : 'Buat peran'}
					</button>
					{#if isEditMode}
						<button class="btn ghost" type="button" onclick={cancelEdit}>Batal</button>
					{/if}
				</div>
			</form>
		{/if}
	</section>
{/if}

<section class="card">
	<div class="card-head">
		<div>
			<h2 class="card-title">Daftar Peran</h2>
			<p class="card-subtitle">
				Peran bawaan sistem dapat diubah hak aksesnya kecuali Administrator, dan tidak dapat
				dihapus.
			</p>
		</div>
		<span class="chip">{roles.length} peran</span>
	</div>

	{#if roles.length === 0}
		<div class="empty">
			<h3>Belum ada peran</h3>
			<p>Buat peran untuk mulai mengatur hak akses pengguna.</p>
		</div>
	{:else}
		<div class="table-wrap">
			<table class="rbac-table">
				<thead>
					<tr>
						<th>Peran</th>
						<th>Deskripsi</th>
						<th>Hak akses</th>
						<th>Pengguna</th>
						<th>Tipe</th>
						{#if data.canManage}
							<th class="col-actions">Aksi</th>
						{/if}
					</tr>
				</thead>
				<tbody>
					{#each roles as role (role.id)}
						<tr>
							<td>
								<div class="device-cell">
									<span class="device-name rbac-role-name">{role.name}</span>
									<span class="device-ip">{role.slug}</span>
								</div>
							</td>
							<td class="rbac-desc">{role.description || '—'}</td>
							<td>
								<div class="permission-tags">
									{#each previewPermissions(role) as label, index (index)}
										<span class="chip">{label}</span>
									{/each}
									{#if role.permissions.length > 3}
										<span class="chip">+{role.permissions.length - 3} lainnya</span>
									{/if}
								</div>
							</td>
							<td>{role.userCount} pengguna</td>
							<td>
								<span class="chip">{role.isSystem ? 'Bawaan sistem' : 'Kustom'}</span>
							</td>
							{#if data.canManage}
								<td>
									<div class="row-actions">
										{#if role.slug !== 'admin'}
											<a class="link" href="{resolve('/settings/roles')}?edit={role.id}"> Ubah </a>
										{:else}
											<span class="chip">Dilindungi</span>
										{/if}
										{#if !role.isSystem && role.userCount === 0}
											<form
												method="POST"
												action="?/delete"
												onsubmit={(event) => confirmDelete(event, role)}
											>
												<input type="hidden" name="id" value={role.id} />
												<button class="link danger" type="submit">Hapus</button>
											</form>
										{:else if !role.isSystem}
											<span class="chip">Masih dipakai</span>
										{/if}
									</div>
								</td>
							{/if}
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
</section>
