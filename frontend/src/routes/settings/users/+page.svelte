<script lang="ts">
	import { resolve } from '$app/paths';
	import { formatDateTime } from '#lib/format';
	import type { AuthUser } from '#lib/types';
	import type { ActionData, PageData } from './$types';

	type UserFormValues = {
		name: string;
		email: string;
		roleId: string;
		waNumber: string;
		isActive: boolean;
	};

	const emptyValues: UserFormValues = {
		name: '',
		email: '',
		roleId: '',
		waNumber: '',
		isActive: true
	};

	let { data, form }: { data: PageData; form: ActionData } = $props();

	const users = $derived(data.users);
	const roles = $derived(data.roles);
	const editTarget = $derived(data.editUser);
	const isEditMode = $derived(Boolean(editTarget || (form?.mode === 'update' && form.editId > 0)));
	const activeEditId = $derived(form?.mode === 'update' ? form.editId : (editTarget?.id ?? 0));
	const editingSelf = $derived(activeEditId > 0 && activeEditId === data.currentUserId);

	const values = $derived.by<UserFormValues>(() => {
		if (form?.mode === 'update' && form.editId > 0) return form.values;
		if (form?.mode === 'create' && !editTarget) return form.values;
		if (editTarget) {
			return {
				name: editTarget.name,
				email: editTarget.email,
				roleId: editTarget.roleId ? String(editTarget.roleId) : '',
				waNumber: editTarget.waNumber,
				isActive: editTarget.isActive
			};
		}
		return emptyValues;
	});

	const fields = $derived(form?.fields ?? {});
	const action = $derived(isEditMode ? '?/update' : '?/create');

	function confirmDelete(event: SubmitEvent, user: AuthUser) {
		if (!window.confirm(`Hapus pengguna "${user.name}" (${user.email})?`)) {
			event.preventDefault();
		}
	}

	function cancelEdit() {
		window.location.href = resolve('/settings/users');
	}
</script>

<svelte:head>
	<title>Manajemen Pengguna · {data.appName} NMS</title>
</svelte:head>

<div class="page-header">
	<div>
		<p class="eyebrow">Pengaturan · RBAC</p>
		<h1>Manajemen Pengguna</h1>
		<p class="muted">
			Kelola akun, peran, dan status aktif pengguna yang dapat masuk ke dashboard monitoring.
		</p>
	</div>
	{#if data.canManage && isEditMode}
		<a class="btn ghost" href={resolve('/settings/users')}>+ Pengguna baru</a>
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
	{#if !data.canLoadRoles}
		<div class="banner danger" role="alert">
			Peran Anda dapat mengelola pengguna tetapi tidak memiliki hak melihat daftar peran. Formulir
			pengguna membutuhkan akses <span class="mono">roles.view</span>.
		</div>
	{/if}

	<section class="card rbac-form-card" id="user-form">
		<div class="card-head">
			<div>
				<h2 class="card-title">
					{isEditMode ? 'Ubah Data Pengguna' : 'Tambah Pengguna Baru'}
				</h2>
				<p class="card-subtitle">
					{isEditMode
						? 'Kosongkan kata sandi bila tidak ingin menggantinya. Perubahan peran berlaku langsung pada sesi berikutnya.'
						: 'Pengguna baru langsung dapat masuk menggunakan email dan kata sandi yang diisi.'}
				</p>
			</div>
			{#if isEditMode}
				<span class="chip">Mode ubah</span>
			{/if}
		</div>

		<form class="device-form" method="POST" {action}>
			{#if isEditMode}
				<input type="hidden" name="id" value={activeEditId} />
			{/if}

			<div class="field" class:has-error={Boolean(fields.name)}>
				<label for="user-name">Nama lengkap</label>
				<input
					id="user-name"
					name="name"
					value={values.name}
					placeholder="Contoh: Budi Santoso"
					minlength="2"
					maxlength="120"
					autocomplete="off"
					required
				/>
				{#if fields.name}
					<p class="field-error">{fields.name}</p>
				{/if}
			</div>

			<div class="field" class:has-error={Boolean(fields.email)}>
				<label for="user-email">Email</label>
				<input
					id="user-email"
					name="email"
					type="email"
					value={values.email}
					placeholder="nama@perusahaan.id"
					maxlength="190"
					autocomplete="off"
					required
				/>
				{#if fields.email}
					<p class="field-error">{fields.email}</p>
				{:else}
					<p class="field-hint">Digunakan sebagai username saat masuk.</p>
				{/if}
			</div>

			<div class="field" class:has-error={Boolean(fields.roleId)}>
				<label for="user-role">Peran</label>
				{#if editingSelf}
					<select id="user-role" disabled>
						{#each roles as role (role.id)}
							<option value={role.id} selected={String(role.id) === values.roleId}>
								{role.name}
							</option>
						{/each}
					</select>
					<input type="hidden" name="roleId" value={values.roleId} />
					<p class="field-hint">Peran akun sendiri tidak dapat diubah dari sesi yang aktif.</p>
				{:else}
					<select id="user-role" name="roleId" required>
						<option value="" selected={values.roleId === ''}>Pilih peran…</option>
						{#each roles as role (role.id)}
							<option value={role.id} selected={String(role.id) === values.roleId}>
								{role.name}
							</option>
						{/each}
					</select>
				{/if}
				{#if fields.roleId}
					<p class="field-error">{fields.roleId}</p>
				{/if}
			</div>

			<div class="field" class:has-error={Boolean(fields.password)}>
				<label for="user-password">
					{isEditMode ? 'Kata sandi baru (opsional)' : 'Kata sandi'}
				</label>
				<input
					id="user-password"
					name="password"
					type="password"
					placeholder={isEditMode ? 'Biarkan kosong jika tidak diubah' : 'Minimal 8 karakter'}
					minlength="8"
					maxlength="72"
					autocomplete="new-password"
					required={!isEditMode}
				/>
				{#if fields.password}
					<p class="field-error">{fields.password}</p>
				{:else}
					<p class="field-hint">
						{isEditMode
							? 'Isi hanya bila ingin mengganti kata sandi pengguna.'
							: 'Gunakan minimal 8 karakter dan maksimal 72 byte.'}
					</p>
				{/if}
			</div>

			<div class="field" class:has-error={Boolean(fields.waNumber)}>
				<label for="user-wa">Nomor WhatsApp (opsional)</label>
				<input
					id="user-wa"
					name="waNumber"
					value={values.waNumber}
					placeholder="+62 812-3456-7890"
					maxlength="32"
					autocomplete="off"
				/>
				{#if fields.waNumber}
					<p class="field-error">{fields.waNumber}</p>
				{:else}
					<p class="field-hint">Kontak pengguna untuk kebutuhan koordinasi operasional.</p>
				{/if}
			</div>

			<div class="field">
				<span class="field-label">Status akun</span>
				{#if editingSelf}
					<label class="checkbox">
						<input type="checkbox" checked disabled />
						Aktif
					</label>
					<input type="hidden" name="isActive" value="on" />
					<p class="field-hint">Akun yang sedang digunakan tidak dapat dinonaktifkan.</p>
				{:else}
					<label class="checkbox">
						<input type="checkbox" name="isActive" checked={values.isActive} />
						Aktif — pengguna dapat masuk ke dashboard
					</label>
				{/if}
			</div>

			<div class="form-actions">
				<button class="btn primary" type="submit">
					{isEditMode ? 'Simpan perubahan' : 'Tambah pengguna'}
				</button>
				{#if isEditMode}
					<button class="btn ghost" type="button" onclick={cancelEdit}>Batal</button>
				{/if}
			</div>
		</form>
	</section>
{/if}

<section class="card">
	<div class="card-head">
		<div>
			<h2 class="card-title">Daftar Pengguna</h2>
			<p class="card-subtitle">
				Menampilkan seluruh akun terdaftar beserta peran, status aktif, dan waktu masuk terakhir.
			</p>
		</div>
		<span class="chip">{users.length} pengguna</span>
	</div>

	{#if users.length === 0}
		<div class="empty">
			<h3>Belum ada pengguna</h3>
			<p>Tambahkan pengguna pertama untuk mulai mengelola akses dashboard.</p>
		</div>
	{:else}
		<div class="table-wrap">
			<table class="rbac-table">
				<thead>
					<tr>
						<th>Pengguna</th>
						<th>Peran</th>
						<th>Status</th>
						<th>Masuk terakhir</th>
						<th>Dibuat</th>
						{#if data.canManage}
							<th class="col-actions">Aksi</th>
						{/if}
					</tr>
				</thead>
				<tbody>
					{#each users as user (user.id)}
						<tr>
							<td>
								<div class="device-cell">
									<span class="device-name rbac-user-name">
										{user.name}
										{#if user.id === data.currentUserId}
											<span class="chip">Anda</span>
										{/if}
									</span>
									<span class="device-ip">{user.email}</span>
									{#if user.waNumber}
										<span class="device-ip">{user.waNumber}</span>
									{/if}
								</div>
							</td>
							<td>
								<span class="chip">{user.roleName || 'Tanpa peran'}</span>
							</td>
							<td>
								<span class={`status ${user.isActive ? 'online' : 'offline'}`}>
									{user.isActive ? 'Aktif' : 'Nonaktif'}
								</span>
							</td>
							<td>{formatDateTime(user.lastLoginAt)}</td>
							<td>{formatDateTime(user.createdAt)}</td>
							{#if data.canManage}
								<td>
									<div class="row-actions">
										<a class="link" href="{resolve('/settings/users')}?edit={user.id}"> Ubah </a>
										{#if user.id !== data.currentUserId}
											<form
												method="POST"
												action="?/delete"
												onsubmit={(event) => confirmDelete(event, user)}
											>
												<input type="hidden" name="id" value={user.id} />
												<button class="link danger" type="submit">Hapus</button>
											</form>
										{:else}
											<span class="chip">Sesi aktif</span>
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
