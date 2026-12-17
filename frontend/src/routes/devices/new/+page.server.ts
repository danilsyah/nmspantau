import { redirect } from '@sveltejs/kit';
import type { Actions } from './$types';
import { ApiError, createDevice } from '#lib/server/api';
import { actionFailure, deviceInputFromForm, publicFormValues } from '#lib/server/form';

export const actions: Actions = {
	create: async ({ request }) => {
		const form = await request.formData();
		const input = deviceInputFromForm(form);

		try {
			await createDevice(input);
		} catch (err) {
			if (err instanceof ApiError) {
				const status = err.status >= 400 && err.status < 500 ? err.status : 502;
				return actionFailure(status, err.message, err.fields, publicFormValues(input));
			}

			console.error('Gagal menambah perangkat:', err);
			return actionFailure(
				502,
				'API tidak dapat dihubungi. Coba lagi.',
				{},
				publicFormValues(input)
			);
		}

		redirect(303, '/devices?notice=created');
	}
};
