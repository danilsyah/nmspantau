import { json } from '@sveltejs/kit';
import type { RequestHandler } from './$types';
import { ApiError, testDeviceConnection } from '#lib/server/api';
import type { ConnectionType, SnmpVersion } from '#lib/types';

interface TestPayload {
	connectionType?: unknown;
	ipAddress?: unknown;
	snmpCommunity?: unknown;
	snmpVersion?: unknown;
	snmpPort?: unknown;
	mikrotikUsername?: unknown;
	mikrotikPassword?: unknown;
	mikrotikPort?: unknown;
	mikrotikUseTls?: unknown;
}

function connectionType(value: unknown): ConnectionType {
	return value === 'api' || value === 'http' ? value : 'snmp';
}

function text(value: unknown): string {
	return typeof value === 'string' ? value : '';
}

export const POST: RequestHandler = async ({ params, request }) => {
	const id = Number(params.id);
	if (!Number.isInteger(id) || id < 1) {
		return json({ error: { message: 'ID perangkat tidak valid.' } }, { status: 400 });
	}

	let body: TestPayload;
	try {
		body = (await request.json()) as TestPayload;
	} catch {
		return json({ error: { message: 'Body permintaan harus JSON yang valid.' } }, { status: 400 });
	}

	const version: SnmpVersion = body.snmpVersion === 'v3' ? 'v3' : 'v2c';

	try {
		const result = await testDeviceConnection(id, {
			connectionType: connectionType(body.connectionType),
			ipAddress: text(body.ipAddress),
			snmpCommunity: text(body.snmpCommunity),
			snmpVersion: version,
			snmpPort: Number(body.snmpPort) || 0,
			mikrotikUsername: text(body.mikrotikUsername),
			mikrotikPassword: text(body.mikrotikPassword),
			mikrotikPort: Number(body.mikrotikPort) || 0,
			mikrotikUseTls: body.mikrotikUseTls === true
		});
		return json({ data: result });
	} catch (err) {
		if (err instanceof ApiError) {
			return json({ error: { message: err.message, fields: err.fields } }, { status: err.status });
		}

		console.error(`Gagal menguji koneksi perangkat ${id}:`, err);
		return json({ error: { message: 'API tidak dapat dihubungi. Coba lagi.' } }, { status: 502 });
	}
};
