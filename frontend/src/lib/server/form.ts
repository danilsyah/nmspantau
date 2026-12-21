import { fail } from '@sveltejs/kit';
import type { DeviceInput } from '#lib/types';

function text(form: FormData, key: string): string {
	const value = form.get(key);
	return typeof value === 'string' ? value.trim() : '';
}

export function deviceInputFromForm(form: FormData): DeviceInput {
	const port = Number(text(form, 'snmpPort'));
	const mikrotikPort = Number(text(form, 'mikrotikPort'));
	const password = form.get('mikrotikPassword');

	return {
		name: text(form, 'name'),
		deviceType: text(form, 'deviceType') as DeviceInput['deviceType'],
		connectionType: (text(form, 'connectionType') || 'snmp') as DeviceInput['connectionType'],
		ipAddress: text(form, 'ipAddress'),
		snmpCommunity: text(form, 'snmpCommunity'),
		snmpVersion: text(form, 'snmpVersion') as DeviceInput['snmpVersion'],
		snmpPort: Number.isFinite(port) ? Math.trunc(port) : 0,
		mikrotikUsername: text(form, 'mikrotikUsername'),
		mikrotikPassword: typeof password === 'string' ? password : '',
		mikrotikPort: Number.isFinite(mikrotikPort) ? Math.trunc(mikrotikPort) : 0,
		mikrotikUseTls: form.get('mikrotikUseTls') === 'on',
		uplinkInterface: text(form, 'uplinkInterface')
	};
}

// Keeps every action failure in the same shape so the UI can render one form
// state type for create, update, and delete flows.
export function actionFailure(
	status: number,
	error: string,
	fields: Record<string, string> = {},
	values: Partial<DeviceInput> = {}
) {
	return fail(status, { error, fields, values });
}

// Passwords must never be echoed back in the page payload after a failed save.
export function publicFormValues(input: DeviceInput): DeviceInput {
	return { ...input, mikrotikPassword: '' };
}
