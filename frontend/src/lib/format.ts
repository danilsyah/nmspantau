const dateTimeFormatter = new Intl.DateTimeFormat('id-ID', {
	dateStyle: 'medium',
	timeStyle: 'short',
	timeZone: 'Asia/Jakarta'
});

const shortDateTimeFormatter = new Intl.DateTimeFormat('id-ID', {
	day: '2-digit',
	month: 'short',
	hour: '2-digit',
	minute: '2-digit',
	hour12: false,
	timeZone: 'Asia/Jakarta'
});

const clockFormatter = new Intl.DateTimeFormat('id-ID', {
	hour: '2-digit',
	minute: '2-digit',
	hour12: false,
	timeZone: 'Asia/Jakarta'
});

export function formatDateTime(value: string | null | undefined): string {
	if (!value) {
		return 'Belum ada data';
	}

	const date = new Date(value);
	if (Number.isNaN(date.getTime())) {
		return 'Belum ada data';
	}

	return `${dateTimeFormatter.format(date)} WIB`;
}

/** Menampilkan tanggal & jam ringkas dalam WIB (mis. 15 Des, 06.41). */
export function formatShortDateTime(value: string | null | undefined): string {
	if (!value) {
		return '—';
	}

	const date = new Date(value);
	if (Number.isNaN(date.getTime())) {
		return '—';
	}

	return shortDateTimeFormatter.format(date);
}

/** Menampilkan jam dalam WIB (mis. 14:32 WIB). */
export function formatClock(value: string | null | undefined): string {
	if (!value) {
		return '—';
	}

	const date = new Date(value);
	if (Number.isNaN(date.getTime())) {
		return '—';
	}

	return `${clockFormatter.format(date)} WIB`;
}

export function formatBps(value: number | null | undefined): string {
	if (value === null || value === undefined || Number.isNaN(value)) {
		return '—';
	}
	if (value < 1_000) {
		return `${Math.round(value)} bps`;
	}
	if (value < 1_000_000) {
		return `${(value / 1_000).toFixed(1)} Kbps`;
	}
	if (value < 1_000_000_000) {
		return `${(value / 1_000_000).toFixed(2)} Mbps`;
	}
	return `${(value / 1_000_000_000).toFixed(2)} Gbps`;
}

export function formatPercent(value: number | null | undefined): string {
	if (value === null || value === undefined || Number.isNaN(value)) {
		return '—';
	}
	return `${value.toFixed(1)}%`;
}

export function formatLatency(value: number | null | undefined): string {
	if (value === null || value === undefined || Number.isNaN(value)) {
		return '—';
	}
	return `${Math.round(value)} ms`;
}

export function formatDbm(value: number | null | undefined): string {
	if (value === null || value === undefined || Number.isNaN(value)) {
		return '—';
	}
	const sign = value > 0 ? '+' : '';
	return `${sign}${value.toFixed(2)} dBm`;
}

export function formatDurationSeconds(totalSeconds: number | null | undefined): string {
	if (
		totalSeconds === null ||
		totalSeconds === undefined ||
		Number.isNaN(totalSeconds) ||
		totalSeconds < 0
	) {
		return '—';
	}

	const total = Math.floor(totalSeconds);
	const days = Math.floor(total / 86400);
	const hours = Math.floor((total % 86400) / 3600);
	const minutes = Math.floor((total % 3600) / 60);
	const seconds = total % 60;

	if (days > 0) {
		return `${days}h ${hours}j ${minutes}m`;
	}
	if (hours > 0) {
		return `${hours}j ${minutes}m`;
	}
	if (minutes > 0) {
		return `${minutes}m ${seconds}d`;
	}
	return `${seconds}d`;
}
