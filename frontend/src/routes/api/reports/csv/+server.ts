import type { RequestHandler } from './$types';
import { fetchNOCReportCSV } from '#lib/server/api';
import type { ReportMode } from '#lib/types';

export const GET: RequestHandler = async ({ url }) => {
	const mode = (url.searchParams.get('mode') ?? 'monthly') as ReportMode;
	const from = url.searchParams.get('from') ?? undefined;
	const to = url.searchParams.get('to') ?? undefined;
	const year = Number(url.searchParams.get('year')) || undefined;
	const month = Number(url.searchParams.get('month')) || undefined;
	const deviceId = Number(url.searchParams.get('deviceId')) || undefined;
	const interfaceName = (url.searchParams.get('interfaceName') ?? '').trim() || undefined;

	const upstream = await fetchNOCReportCSV({
		mode,
		from,
		to,
		year,
		month,
		deviceId,
		interfaceName
	});
	const body = await upstream.arrayBuffer();

	return new Response(body, {
		status: upstream.status,
		headers: {
			'content-type': upstream.headers.get('content-type') ?? 'text/csv; charset=utf-8',
			'content-disposition':
				upstream.headers.get('content-disposition') ?? 'attachment; filename="laporan-noc.csv"'
		}
	});
};
