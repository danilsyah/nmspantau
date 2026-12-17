import { fail } from '@sveltejs/kit';
import type { Actions, PageServerLoad } from './$types';
import {
	ApiError,
	getBrandingSettings,
	getTelegramSettings,
	getWhatsAppSettings,
	saveBrandingSettings
} from '#lib/server/api';

type BrandingFormState = {
	success: string;
	error: string;
	fields: Record<string, string>;
	brandName: string;
};

function formState(partial: Partial<BrandingFormState> = {}): BrandingFormState {
	return {
		success: '',
		error: '',
		fields: {},
		brandName: '',
		...partial
	};
}

function text(form: FormData, key: string): string {
	const value = form.get(key);
	return typeof value === 'string' ? value.trim() : '';
}

export const load: PageServerLoad = async () => {
	try {
		const [branding, whatsapp, telegram] = await Promise.all([
			getBrandingSettings(),
			getWhatsAppSettings(),
			getTelegramSettings()
		]);
		return {
			branding,
			whatsapp,
			telegram,
			apiError: ''
		};
	} catch (err) {
		console.error('Gagal memuat pengaturan umum:', err);
		return {
			branding: null,
			whatsapp: null,
			telegram: null,
			apiError:
				'Tidak dapat memuat pengaturan sistem. Pastikan service api berjalan, lalu muat ulang halaman.'
		};
	}
};

export const actions: Actions = {
	saveBranding: async ({ request }) => {
		const form = await request.formData();
		const brandName = text(form, 'brandName');

		try {
			const branding = await saveBrandingSettings({ brandName });
			return formState({
				success: `Nama brand WiFi diperbarui menjadi "${branding.brandName}".`,
				brandName: branding.brandName
			});
		} catch (err) {
			if (err instanceof ApiError) {
				const status = err.status >= 400 && err.status < 500 ? err.status : 502;
				return fail(status, formState({ error: err.message, fields: err.fields, brandName }));
			}

			console.error('Gagal menyimpan nama brand WiFi:', err);
			return fail(
				502,
				formState({
					error: 'API tidak dapat dihubungi. Coba lagi.',
					brandName
				})
			);
		}
	}
};
