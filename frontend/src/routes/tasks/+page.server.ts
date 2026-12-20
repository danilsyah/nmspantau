import { fail } from '@sveltejs/kit';
import type { Actions, PageServerLoad } from './$types';
import {
	ApiError,
	createNOCTask,
	deleteNOCTask,
	listDevices,
	listNOCTasks,
	updateNOCTask
} from '#lib/server/api';
import type {
	Device,
	NocTask,
	NocTaskAssignee,
	NocTaskCategory,
	NocTaskPriority,
	NocTaskStatus,
	NocTaskSummary
} from '#lib/types';

function str(form: FormData, key: string): string {
	const v = form.get(key);
	return typeof v === 'string' ? v.trim() : '';
}

function parseDueAt(raw: string): string | null {
	if (!raw) return null;
	// Input datetime-local is in Asia/Jakarta (+07:00)
	const withOffset = raw.length === 16 ? `${raw}:00+07:00` : `${raw}+07:00`;
	const d = new Date(withOffset);
	return Number.isNaN(d.getTime()) ? null : d.toISOString();
}

export const load: PageServerLoad = async ({ url }) => {
	let tasks: NocTask[] = [];
	let summary: NocTaskSummary = {
		total: 0,
		backlog: 0,
		todo: 0,
		inProgress: 0,
		done: 0,
		active: 0,
		overdue: 0
	};
	let assignees: NocTaskAssignee[] = [];
	let devices: Device[] = [];
	let apiError: string | null = null;

	try {
		const [taskData, devRows] = await Promise.all([
			listNOCTasks(),
			listDevices().catch(() => [] as Device[])
		]);
		tasks = taskData.tasks;
		summary = taskData.summary;
		assignees = taskData.assignees;
		devices = devRows;
	} catch (err) {
		console.error('Gagal memuat tugas NOC:', err);
		apiError = 'Tidak dapat terhubung ke API tugas NOC. Pastikan service api berjalan.';
	}

	const prefill =
		url.searchParams.get('new') === '1'
			? {
					title: (url.searchParams.get('title') ?? '').slice(0, 180),
					description: (url.searchParams.get('description') ?? '').slice(0, 500),
					deviceId: Number(url.searchParams.get('deviceId')) || null,
					subjectName: (url.searchParams.get('subject') ?? '').slice(0, 190),
					category: (url.searchParams.get('category') as NocTaskCategory) || 'outage',
					priority: (url.searchParams.get('priority') as NocTaskPriority) || 'high'
				}
			: null;

	return {
		tasks,
		summary,
		assignees,
		devices,
		prefill,
		apiError
	};
};

export const actions: Actions = {
	create: async ({ request }) => {
		const form = await request.formData();
		try {
			await createNOCTask({
				title: str(form, 'title'),
				description: str(form, 'description'),
				status: (str(form, 'status') as NocTaskStatus) || 'todo',
				priority: (str(form, 'priority') as NocTaskPriority) || 'medium',
				category: (str(form, 'category') as NocTaskCategory) || 'outage',
				deviceId: Number(str(form, 'deviceId')) || null,
				subjectName: str(form, 'subjectName'),
				assigneeId: Number(str(form, 'assigneeId')) || null,
				dueAt: parseDueAt(str(form, 'dueAt')),
				resolutionNote: str(form, 'resolutionNote')
			});
			return { notice: 'Tugas NOC baru berhasil ditambahkan.' };
		} catch (err) {
			if (err instanceof ApiError) {
				return fail(err.status >= 400 && err.status < 500 ? err.status : 502, {
					error: err.message,
					fields: err.fields
				});
			}
			return fail(502, { error: 'Gagal menyimpan tugas NOC.' });
		}
	},

	update: async ({ request }) => {
		const form = await request.formData();
		const id = Number(str(form, 'id'));
		if (!Number.isInteger(id) || id < 1) {
			return fail(400, { error: 'ID tugas tidak valid.' });
		}
		try {
			await updateNOCTask(id, {
				title: str(form, 'title'),
				description: str(form, 'description'),
				status: (str(form, 'status') as NocTaskStatus) || 'todo',
				priority: (str(form, 'priority') as NocTaskPriority) || 'medium',
				category: (str(form, 'category') as NocTaskCategory) || 'outage',
				deviceId: Number(str(form, 'deviceId')) || null,
				subjectName: str(form, 'subjectName'),
				assigneeId: Number(str(form, 'assigneeId')) || null,
				dueAt: parseDueAt(str(form, 'dueAt')),
				resolutionNote: str(form, 'resolutionNote')
			});
			return { notice: 'Tugas NOC berhasil diperbarui.' };
		} catch (err) {
			if (err instanceof ApiError) {
				return fail(err.status >= 400 && err.status < 500 ? err.status : 502, {
					error: err.message,
					fields: err.fields
				});
			}
			return fail(502, { error: 'Gagal memperbarui tugas NOC.' });
		}
	},

	delete: async ({ request }) => {
		const form = await request.formData();
		const id = Number(str(form, 'id'));
		if (!Number.isInteger(id) || id < 1) {
			return fail(400, { error: 'ID tugas tidak valid.' });
		}
		try {
			await deleteNOCTask(id);
			return { notice: 'Tugas NOC berhasil dihapus.' };
		} catch (err) {
			if (err instanceof ApiError) {
				return fail(err.status >= 400 && err.status < 500 ? err.status : 502, {
					error: err.message
				});
			}
			return fail(502, { error: 'Gagal menghapus tugas NOC.' });
		}
	}
};
