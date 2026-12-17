import { fail, redirect } from '@sveltejs/kit';
import type { Actions, PageServerLoad } from './$types';
import {
	ApiError,
	createRole,
	deleteRole,
	listPermissions,
	listRoles,
	updateRole
} from '#lib/server/api';
import type { PermissionItem, Role, RoleInput } from '#lib/types';

type RoleFormValues = {
	name: string;
	description: string;
	permissions: string[];
};

type RoleFormState = {
	mode: 'create' | 'update';
	editId: number;
	success: string;
	error: string;
	fields: Record<string, string>;
	values: RoleFormValues;
};

const emptyValues: RoleFormValues = {
	name: '',
	description: '',
	permissions: []
};

function formState(partial: Partial<RoleFormState> = {}): RoleFormState {
	return {
		mode: 'create',
		editId: 0,
		success: '',
		error: '',
		fields: {},
		values: { ...emptyValues, permissions: [] },
		...partial
	};
}

function text(form: FormData, key: string): string {
	const value = form.get(key);
	return typeof value === 'string' ? value.trim() : '';
}

function positiveInt(value: string | null): number {
	const parsed = Number(value);
	return Number.isInteger(parsed) && parsed > 0 ? parsed : 0;
}

function valuesFromForm(form: FormData): RoleFormValues {
	return {
		name: text(form, 'name'),
		description: text(form, 'description'),
		permissions: form
			.getAll('permissions')
			.map((value) => (typeof value === 'string' ? value.trim() : ''))
			.filter(Boolean)
	};
}

function inputFrom(values: RoleFormValues): RoleInput {
	return {
		name: values.name,
		description: values.description,
		permissions: values.permissions
	};
}

function errorState(
	err: unknown,
	fallback: string,
	values: RoleFormValues,
	partial: Partial<RoleFormState> = {}
) {
	if (err instanceof ApiError) {
		const status = err.status >= 400 && err.status < 500 ? err.status : 502;
		return fail(status, formState({ error: err.message, fields: err.fields, values, ...partial }));
	}

	console.error(fallback, err);
	return fail(
		502,
		formState({ error: 'API tidak dapat dihubungi. Coba lagi.', values, ...partial })
	);
}

const NOTICES: Record<string, string> = {
	created: 'Peran baru berhasil dibuat.',
	updated: 'Peran dan hak akses berhasil diperbarui.',
	deleted: 'Peran berhasil dihapus.'
};

export const load: PageServerLoad = async ({ url, locals }) => {
	const noticeKey = url.searchParams.get('notice') ?? '';
	const editId = positiveInt(url.searchParams.get('edit'));

	let roles: Role[] = [];
	let permissions: PermissionItem[] = [];
	let apiError = '';

	try {
		const [roleList, permissionList] = await Promise.all([listRoles(), listPermissions()]);
		roles = roleList;
		permissions = permissionList;
	} catch (err) {
		console.error('Gagal memuat peran & hak akses:', err);
		apiError =
			'Tidak dapat memuat data peran dan hak akses. Pastikan service api berjalan, lalu muat ulang halaman.';
	}

	const editRole = editId > 0 ? (roles.find((role) => role.id === editId) ?? null) : null;

	return {
		roles,
		permissions,
		editRole,
		canManage: locals.permissions.includes('roles.manage'),
		notice: NOTICES[noticeKey] ?? '',
		apiError
	};
};

export const actions: Actions = {
	create: async ({ request, locals }) => {
		if (!locals.permissions.includes('roles.manage')) {
			return fail(403, formState({ error: 'Anda tidak memiliki hak akses untuk membuat peran.' }));
		}

		const form = await request.formData();
		const values = valuesFromForm(form);

		try {
			await createRole(inputFrom(values));
		} catch (err) {
			return errorState(err, 'Gagal membuat peran:', values, { mode: 'create', editId: 0 });
		}

		redirect(303, '/settings/roles?notice=created');
	},

	update: async ({ request, locals }) => {
		if (!locals.permissions.includes('roles.manage')) {
			return fail(403, formState({ error: 'Anda tidak memiliki hak akses untuk mengubah peran.' }));
		}

		const form = await request.formData();
		const id = positiveInt(text(form, 'id'));
		const values = valuesFromForm(form);
		const partial = { mode: 'update' as const, editId: id };

		if (id < 1) {
			return fail(400, formState({ error: 'ID peran tidak valid.', values, ...partial }));
		}

		try {
			await updateRole(id, inputFrom(values));
		} catch (err) {
			return errorState(err, 'Gagal memperbarui peran:', values, partial);
		}

		redirect(303, '/settings/roles?notice=updated');
	},

	delete: async ({ request, locals }) => {
		if (!locals.permissions.includes('roles.manage')) {
			return fail(
				403,
				formState({ error: 'Anda tidak memiliki hak akses untuk menghapus peran.' })
			);
		}

		const form = await request.formData();
		const id = positiveInt(text(form, 'id'));

		if (id < 1) {
			return fail(400, formState({ error: 'ID peran tidak valid.' }));
		}

		try {
			await deleteRole(id);
		} catch (err) {
			return errorState(err, 'Gagal menghapus peran:', { ...emptyValues, permissions: [] });
		}

		redirect(303, '/settings/roles?notice=deleted');
	}
};
