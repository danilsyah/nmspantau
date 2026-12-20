import { json } from '@sveltejs/kit';
import type { RequestHandler } from './$types';
import { ApiError, moveNOCTask } from '#lib/server/api';
import type { NocTaskStatus } from '#lib/types';

export const PATCH: RequestHandler = async ({ params, request }) => {
	const id = Number(params.id);
	if (!Number.isInteger(id) || id < 1) {
		return json({ error: { message: 'ID tugas tidak valid.' } }, { status: 400 });
	}

	let body: { status?: NocTaskStatus; position?: number; resolutionNote?: string };
	try {
		body = (await request.json()) as {
			status?: NocTaskStatus;
			position?: number;
			resolutionNote?: string;
		};
	} catch {
		return json({ error: { message: 'Body JSON tidak valid.' } }, { status: 400 });
	}

	if (!body.status) {
		return json({ error: { message: 'Status wajib diisi.' } }, { status: 400 });
	}

	try {
		const task = await moveNOCTask(id, {
			status: body.status,
			position: body.position,
			resolutionNote: body.resolutionNote
		});
		return json({ data: task });
	} catch (err) {
		if (err instanceof ApiError) {
			return json(
				{ error: { message: err.message, fields: err.fields } },
				{ status: err.status }
			);
		}
		return json({ error: { message: 'Gagal memindahkan tugas.' } }, { status: 502 });
	}
};
