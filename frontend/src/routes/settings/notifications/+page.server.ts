import { fail } from '@sveltejs/kit';
import type { Actions, PageServerLoad } from './$types';
import {
	ApiError,
	getSubscriberAlertSettings,
	getTelegramSettings,
	getWhatsAppSettings,
	saveSubscriberAlertSettings,
	saveTelegramSettings,
	saveWhatsAppSettings,
	testTelegramGateway,
	testWhatsAppGateway
} from '#lib/server/api';

type Channel = 'whatsapp' | 'telegram' | 'subscriber';

type NotificationFormState = {
	channel: Channel;
	success: string;
	error: string;
	fields: Record<string, string>;
	groupId: string;
	chatId: string;
	dropPercent?: number;
	minSessions?: number;
};

function formState(partial: Partial<NotificationFormState> = {}): NotificationFormState {
	return {
		channel: 'whatsapp',
		success: '',
		error: '',
		fields: {},
		groupId: '',
		chatId: '',
		...partial
	};
}

function text(form: FormData, key: string): string {
	const value = form.get(key);
	return typeof value === 'string' ? value.trim() : '';
}

function checkbox(form: FormData, key: string): boolean {
	return form.get(key) === 'on' || form.get(key) === 'true';
}

export const load: PageServerLoad = async ({ url }) => {
	const requestedChannel = url.searchParams.get('channel');
	const initialChannel: Channel = requestedChannel === 'telegram' ? 'telegram' : 'whatsapp';

	try {
		const [whatsapp, telegram, subscriberAlert] = await Promise.all([
			getWhatsAppSettings(),
			getTelegramSettings(),
			getSubscriberAlertSettings().catch(() => ({
				enabled: true,
				dropPercent: 20,
				minSessions: 10,
				updatedAt: null
			}))
		]);
		return {
			whatsapp,
			telegram,
			subscriberAlert,
			initialChannel,
			apiError: ''
		};
	} catch (err) {
		console.error('Gagal memuat pengaturan notifikasi:', err);
		return {
			whatsapp: null,
			telegram: null,
			subscriberAlert: null,
			initialChannel,
			apiError:
				'Tidak dapat memuat pengaturan notifikasi. Pastikan service api berjalan, lalu muat ulang halaman.'
		};
	}
};

export const actions: Actions = {
	save: async ({ request }) => {
		const form = await request.formData();
		const enabled = checkbox(form, 'enabled');
		const token = text(form, 'token');
		const groupId = text(form, 'groupId');

		try {
			const settings = await saveWhatsAppSettings({ enabled, token, groupId });
			return formState({
				channel: 'whatsapp',
				success: settings.active
					? 'Pengaturan WhatsApp gateway berhasil disimpan.'
					: 'Notifikasi WhatsApp dinonaktifkan.',
				groupId: settings.groupId
			});
		} catch (err) {
			if (err instanceof ApiError) {
				const status = err.status >= 400 && err.status < 500 ? err.status : 502;
				return fail(
					status,
					formState({ channel: 'whatsapp', error: err.message, fields: err.fields, groupId })
				);
			}

			console.error('Gagal menyimpan pengaturan WhatsApp:', err);
			return fail(
				502,
				formState({
					channel: 'whatsapp',
					error: 'API tidak dapat dihubungi. Coba lagi.',
					groupId
				})
			);
		}
	},

	test: async () => {
		try {
			await testWhatsAppGateway();
			return formState({
				channel: 'whatsapp',
				success: 'Pesan uji berhasil dikirim ke grup WhatsApp.'
			});
		} catch (err) {
			if (err instanceof ApiError) {
				const status = err.status >= 400 && err.status < 500 ? err.status : 502;
				return fail(status, formState({ channel: 'whatsapp', error: err.message }));
			}

			console.error('Gagal mengirim pesan uji WhatsApp:', err);
			return fail(
				502,
				formState({ channel: 'whatsapp', error: 'API tidak dapat dihubungi. Coba lagi.' })
			);
		}
	},

	saveTelegram: async ({ request }) => {
		const form = await request.formData();
		const enabled = checkbox(form, 'enabled');
		const botToken = text(form, 'botToken');
		const chatId = text(form, 'chatId');

		try {
			const settings = await saveTelegramSettings({ enabled, botToken, chatId });
			return formState({
				channel: 'telegram',
				success: settings.active
					? 'Pengaturan bot Telegram berhasil disimpan.'
					: 'Notifikasi Telegram dinonaktifkan.',
				chatId: settings.chatId
			});
		} catch (err) {
			if (err instanceof ApiError) {
				const status = err.status >= 400 && err.status < 500 ? err.status : 502;
				return fail(
					status,
					formState({ channel: 'telegram', error: err.message, fields: err.fields, chatId })
				);
			}

			console.error('Gagal menyimpan pengaturan Telegram:', err);
			return fail(
				502,
				formState({
					channel: 'telegram',
					error: 'API tidak dapat dihubungi. Coba lagi.',
					chatId
				})
			);
		}
	},

	testTelegram: async () => {
		try {
			await testTelegramGateway();
			return formState({
				channel: 'telegram',
				success: 'Pesan uji berhasil dikirim ke Telegram.'
			});
		} catch (err) {
			if (err instanceof ApiError) {
				const status = err.status >= 400 && err.status < 500 ? err.status : 502;
				return fail(status, formState({ channel: 'telegram', error: err.message }));
			}

			console.error('Gagal mengirim pesan uji Telegram:', err);
			return fail(
				502,
				formState({ channel: 'telegram', error: 'API tidak dapat dihubungi. Coba lagi.' })
			);
		}
	},

	saveSubscriberAlert: async ({ request }) => {
		const form = await request.formData();
		const enabled = checkbox(form, 'enabled');
		const dropPercent = Number(text(form, 'dropPercent'));
		const minSessions = Number(text(form, 'minSessions'));

		try {
			const settings = await saveSubscriberAlertSettings({
				enabled,
				dropPercent: Number.isFinite(dropPercent) ? Math.round(dropPercent) : 20,
				minSessions: Number.isFinite(minSessions) ? Math.round(minSessions) : 10
			});
			return formState({
				channel: 'subscriber',
				success: settings.enabled
					? `Ambang notifikasi penurunan massal disimpan (≥ ${settings.dropPercent}%, min. ${settings.minSessions} sesi).`
					: 'Notifikasi penurunan massal pelanggan dinonaktifkan.',
				dropPercent: settings.dropPercent,
				minSessions: settings.minSessions
			});
		} catch (err) {
			if (err instanceof ApiError) {
				const status = err.status >= 400 && err.status < 500 ? err.status : 502;
				return fail(
					status,
					formState({
						channel: 'subscriber',
						error: err.message,
						fields: err.fields,
						dropPercent,
						minSessions
					})
				);
			}

			console.error('Gagal menyimpan pengaturan notifikasi pelanggan:', err);
			return fail(
				502,
				formState({
					channel: 'subscriber',
					error: 'API tidak dapat dihubungi. Coba lagi.',
					dropPercent,
					minSessions
				})
			);
		}
	}
};
