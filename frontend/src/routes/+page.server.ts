import type { PageServerLoad } from './$types';
import {
	listDevices,
	listInterfaces,
	listDevicePingHealth,
	listTraffic,
	listDeviceTraffic,
	getSubscribersSummary,
	getNOCTaskSummary
} from '#lib/server/api';
import type {
	Device,
	InterfaceInfo,
	NocTaskSummary,
	PingDeviceTargetHealth,
	SubscriberSummary,
	TrafficPoint
} from '#lib/types';

const ranges = ['1h', '6h', '24h'];
const rangeLabels: Record<string, string> = { '1h': '1 jam', '6h': '6 jam', '24h': '24 jam' };

export const load: PageServerLoad = async ({ url }) => {
	const requested = url.searchParams.get('range') ?? '1h';
	const range = ranges.includes(requested) ? requested : '1h';
	const rawDevice = url.searchParams.get('device') ?? '0';
	const device = /^\d+$/.test(rawDevice) ? Number(rawDevice) : 0;
	const iface = (url.searchParams.get('iface') ?? '').slice(0, 128);

	let devices: Device[] = [];
	let interfaces: InterfaceInfo[] = [];
	let traffic: TrafficPoint[] = [];
	let pingHealth: PingDeviceTargetHealth[] = [];
	let subscriberSummary: SubscriberSummary | null = null;
	let taskSummary: NocTaskSummary | null = null;
	let apiError: string | null = null;

	try {
		const [deviceRows, interfaceRows, trafficRows, healthRows, subSummary, tSummary] =
			await Promise.all([
				listDevices(),
				device > 0
					? listInterfaces(device).catch(() => [] as InterfaceInfo[])
					: Promise.resolve([] as InterfaceInfo[]),
				(device > 0 ? listDeviceTraffic(device, iface, range) : listTraffic(range)).catch(
					() => [] as TrafficPoint[]
				),
				listDevicePingHealth().catch(() => [] as PingDeviceTargetHealth[]),
				getSubscribersSummary().catch(() => null),
				getNOCTaskSummary().catch(() => null)
			]);
		devices = deviceRows;
		interfaces = interfaceRows;
		traffic = trafficRows;
		pingHealth = healthRows;
		subscriberSummary = subSummary;
		taskSummary = tSummary;
	} catch (err) {
		console.error('Gagal memuat data dashboard:', err);
		apiError = 'Tidak dapat terhubung ke API monitoring. Pastikan service api berjalan.';
	}

	return {
		devices,
		interfaces,
		traffic,
		pingHealth,
		subscriberSummary,
		taskSummary,
		range,
		rangeLabels,
		device,
		iface,
		apiError
	};
};
