import { fail, redirect } from '@sveltejs/kit';
import type { Actions, PageServerLoad } from './$types';
import {
	ApiError,
	createUser,
	deleteUser,
	listRoles,
	listUsers,
	updateUser
} from '#lib/server/api';
import type { AuthUser, Role, UserInput } from '#lib/types';

type UserFormValues = {
	name: string;
	email: string;
	roleId: string;
	waNumber: string;
	isActive: boolean;
};

type UserFormState = {
	mode: 'create' | 'update';
	editId: number;
	success: string;
	error: string;
	fields: Record<string, string>;
	values: UserFormValues;
};

const emptyValues: UserFormValues = {
	name: '',
	email: '',
	roleId: '',
	waNumber: '',
	isActive: true
};

function formState(partial: Partial<UserFormState> = {}): UserFormState {
	return {
		mode: 'create',
		editId: 0,
		success: '',
		error: '',
		fields: {},
		values: { ...emptyValues },
		...partial
	};
}

function text(form: FormData, key: string): string {
	const value = form.get(key);
	return typeof value === 'string' ? value.trim() : '';
}

function rawText(form: FormData, key: string): string {
	const value = form.get(key);
	return typeof value === 'string' ? value : '';
}

function positiveInt(value: string | null): number {
	const parsed = Number(value);
	return Number.isInteger(parsed) && parsed > 0 ? parsed : 0;
}

function valuesFromForm(form: FormData): UserFormValues {
	return {
		name: text(form, 'name'),
		email: text(form, 'email'),
		roleId: text(form, 'roleId'),
		waNumber: text(form, 'waNumber'),
		isActive: form.get('isActive') === 'on'
	};
}

function inputFrom(values: UserFormValues, password: string): UserInput {
	return {
		name: values.name,
		email: values.email,
		password,
		roleId: Number(values.roleId) || 0,
		waNumber: values.waNumber,
		isActive: values.isActive
	};
}

function errorState(
	err: unknown,
	fallback: string,
	values: UserFormValues,
	partial: Partial<UserFormState> = {}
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
	created: 'Pengguna baru berhasil ditambahkan.',
	updated: 'Data pengguna berhasil diperbarui.',
	deleted: 'Pengguna berhasil dihapus.'
};

export const load: PageServerLoad = async ({ url, locals }) => {
	const noticeKey = url.searchParams.get('notice') ?? '';
	const editId = positiveInt(url.searchParams.get('edit'));
	const canManage = locals.permissions.includes('users.manage');
	const canLoadRoles = locals.permissions.includes('roles.view');

	let users: AuthUser[] = [];
	let roles: Role[] = [];
	let apiError = '';

	try {
		const [userList, roleList] = await Promise.all([
			listUsers(),
			canLoadRoles ? listRoles() : Promise.resolve([] as Role[])
		]);
		users = userList;
		roles = roleList;
	} catch (err) {
		console.error('Gagal memuat manajemen pengguna:', err);
		apiError =
			'Tidak dapat memuat data pengguna. Pastikan service api berjalan, lalu muat ulang halaman.';
	}

	return {
		users,
		roles,
		canManage,
		canLoadRoles,
		currentUserId: locals.user?.id ?? 0,
		editUser: editId > 0 ? (users.find((user) => user.id === editId) ?? null) : null,
		notice: NOTICES[noticeKey] ?? '',
		apiError
	};
};

export const actions: Actions = {
	create: async ({ request, locals }) => {
		if (!locals.permissions.includes('users.manage')) {
			return fail(
				403,
				formState({ error: 'Anda tidak memiliki hak akses untuk menambah pengguna.' })
			);
		}

		const form = await request.formData();
		const values = valuesFromForm(form);
		const password = rawText(form, 'password');

		try {
			await createUser(inputFrom(values, password));
		} catch (err) {
			return errorState(err, 'Gagal menambah pengguna:', values, { mode: 'create', editId: 0 });
		}

		redirect(303, '/settings/users?notice=created');
	},

	update: async ({ request, locals }) => {
		if (!locals.permissions.includes('users.manage')) {
			return fail(
				403,
				formState({ error: 'Anda tidak memiliki hak akses untuk mengubah pengguna.' })
			);
		}

		const form = await request.formData();
		const id = positiveInt(text(form, 'id'));
		const values = valuesFromForm(form);
		const password = rawText(form, 'password');
		const partial = { mode: 'update' as const, editId: id };

		if (id < 1) {
			return fail(400, formState({ error: 'ID pengguna tidak valid.', values, ...partial }));
		}

		try {
			await updateUser(id, inputFrom(values, password));
		} catch (err) {
			return errorState(err, 'Gagal memperbarui pengguna:', values, partial);
		}

		redirect(303, '/settings/users?notice=updated');
	},

	delete: async ({ request, locals }) => {
		if (!locals.permissions.includes('users.manage')) {
			return fail(
				403,
				formState({ error: 'Anda tidak memiliki hak akses untuk menghapus pengguna.' })
			);
		}

		const form = await request.formData();
		const id = positiveInt(text(form, 'id'));

		if (id < 1) {
			return fail(400, formState({ error: 'ID pengguna tidak valid.' }));
		}

		try {
			await deleteUser(id);
		} catch (err) {
			return errorState(err, 'Gagal menghapus pengguna:', { ...emptyValues });
		}

		redirect(303, '/settings/users?notice=deleted');
	}
};
