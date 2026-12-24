import { fail } from '@sveltejs/kit';
import type { Actions, PageServerLoad } from './$types';
import {
	ApiError,
	getBrandingSettings,
	getOnuMaintenanceSettings,
	getTelegramSettings,
	getWhatsAppSettings,
	saveBrandingSettings,
	saveOnuMaintenanceSettings
} from '#lib/server/api';

type SettingsFormState = {
	success: string;
	error: string;
	appFields: Record<string, string>;
	brandFields: Record<string, string>;
	onuFields: Record<string, string>;
	appName: string;
	brandName: string;
	autoArchiveDays: string;
};

function formState(partial: Partial<SettingsFormState> = {}): SettingsFormState {
	return {
		success: '',
		error: '',
		appFields: {},
		brandFields: {},
		onuFields: {},
		appName: '',
		brandName: '',
		autoArchiveDays: '',
		...partial
	};
}

function text(form: FormData, key: string): string {
	const value = form.get(key);
	return typeof value === 'string' ? value.trim() : '';
}

export const load: PageServerLoad = async () => {
	try {
		const [branding, whatsapp, telegram, onuMaintenance] = await Promise.all([
			getBrandingSettings(),
			getWhatsAppSettings(),
			getTelegramSettings(),
			getOnuMaintenanceSettings().catch(() => ({ autoArchiveDays: 7, updatedAt: null }))
		]);
		return {
			branding,
			whatsapp,
			telegram,
			onuMaintenance,
			apiError: ''
		};
	} catch (err) {
		console.error('Gagal memuat pengaturan umum:', err);
		return {
			branding: null,
			whatsapp: null,
			telegram: null,
			onuMaintenance: null,
			apiError:
				'Tidak dapat memuat pengaturan sistem. Pastikan service api berjalan, lalu muat ulang halaman.'
		};
	}
};

export const actions: Actions = {
	saveAppName: async ({ request }) => {
		const form = await request.formData();
		const appName = text(form, 'appName');

		try {
			const settings = await saveBrandingSettings({ appName });
			return formState({
				success: `Nama aplikasi diperbarui menjadi "${settings.appName}".`,
				appName: settings.appName,
				brandName: settings.brandName
			});
		} catch (err) {
			if (err instanceof ApiError) {
				const status = err.status >= 400 && err.status < 500 ? err.status : 502;
				return fail(status, formState({ error: err.message, appFields: err.fields, appName }));
			}

			console.error('Gagal menyimpan nama aplikasi:', err);
			return fail(502, formState({ error: 'API tidak dapat dihubungi. Coba lagi.', appName }));
		}
	},

	saveBranding: async ({ request }) => {
		const form = await request.formData();
		const brandName = text(form, 'brandName');

		try {
			const branding = await saveBrandingSettings({ brandName });
			return formState({
				success: `Nama brand WiFi diperbarui menjadi "${branding.brandName}".`,
				appName: branding.appName,
				brandName: branding.brandName
			});
		} catch (err) {
			if (err instanceof ApiError) {
				const status = err.status >= 400 && err.status < 500 ? err.status : 502;
				return fail(status, formState({ error: err.message, brandFields: err.fields, brandName }));
			}

			console.error('Gagal menyimpan nama brand WiFi:', err);
			return fail(502, formState({ error: 'API tidak dapat dihubungi. Coba lagi.', brandName }));
		}
	},

	saveOnuMaintenance: async ({ request }) => {
		const form = await request.formData();
		const rawDays = text(form, 'autoArchiveDays');
		const parsed = Number(rawDays);
		if (!/^\d+$/.test(rawDays) || !Number.isInteger(parsed) || parsed < 0 || parsed > 365) {
			return fail(
				422,
				formState({
					error: 'Batas hari auto-arsip ONU harus berupa angka bulat antara 0 hingga 365.',
					onuFields: { autoArchiveDays: 'Masukkan angka 0 hingga 365 hari (0 = nonaktif).' },
					autoArchiveDays: rawDays
				})
			);
		}

		try {
			const saved = await saveOnuMaintenanceSettings(parsed);
			const archivedMsg =
				saved.archivedNow && saved.archivedNow > 0
					? ` ${saved.archivedNow} ONU lama offline langsung diarsipkan.`
					: '';
			const summary =
				saved.autoArchiveDays === 0
					? 'Auto-arsip ONU lama offline dinonaktifkan (hanya arsip manual).'
					: `Auto-arsip ONU diatur ke ${saved.autoArchiveDays} hari offline berturut-turut.${archivedMsg}`;
			return formState({
				success: summary,
				autoArchiveDays: String(saved.autoArchiveDays)
			});
		} catch (err) {
			if (err instanceof ApiError) {
				const status = err.status >= 400 && err.status < 500 ? err.status : 502;
				return fail(
					status,
					formState({
						error: err.message,
						onuFields: err.fields,
						autoArchiveDays: rawDays
					})
				);
			}
			console.error('Gagal menyimpan pengaturan pemeliharaan ONU:', err);
			return fail(
				502,
				formState({ error: 'API tidak dapat dihubungi. Coba lagi.', autoArchiveDays: rawDays })
			);
		}
	}
};
