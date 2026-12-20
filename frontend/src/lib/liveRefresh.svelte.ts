import { onMount } from 'svelte';
import { refreshAll } from '$app/navigation';

const timeFormatter = new Intl.DateTimeFormat('id-ID', {
	hour: '2-digit',
	minute: '2-digit',
	second: '2-digit',
	hour12: false,
	timeZone: 'Asia/Jakarta'
});

const VISIBILITY_REFRESH_MIN_GAP_MS = 10_000;

export interface LiveRefreshController {
	readonly intervalSeconds: number;
	readonly secondsLeft: number;
	readonly paused: boolean;
	readonly refreshing: boolean;
	readonly lastUpdated: string | null;
	refreshNow: () => Promise<void>;
	togglePause: () => void;
}

/**
 * Deep module encapsulating auto-refresh countdown, tab-visibility throttling,
 * concurrency locking, and error-safe `refreshAll()` execution.
 */
export function createLiveRefresh(intervalSeconds = 30): LiveRefreshController {
	let secondsLeft = $state(intervalSeconds);
	let paused = $state(false);
	let refreshing = $state(false);
	let lastUpdated = $state<string | null>(null);
	let lastRefreshAt = Date.now();

	async function refreshNow(): Promise<void> {
		if (refreshing) return;
		refreshing = true;
		try {
			await refreshAll();
			const nowMs = Date.now();
			lastRefreshAt = nowMs;
			lastUpdated = timeFormatter.format(nowMs);
		} catch (err) {
			console.error('Gagal memperbarui data live:', err);
		} finally {
			secondsLeft = intervalSeconds;
			refreshing = false;
		}
	}

	function togglePause(): void {
		paused = !paused;
	}

	onMount(() => {
		const timer = setInterval(() => {
			if (paused || document.hidden) return;
			secondsLeft -= 1;
			if (secondsLeft <= 0) void refreshNow();
		}, 1000);

		const onVisibilityChange = () => {
			if (
				!document.hidden &&
				!paused &&
				Date.now() - lastRefreshAt >= VISIBILITY_REFRESH_MIN_GAP_MS
			) {
				void refreshNow();
			}
		};
		document.addEventListener('visibilitychange', onVisibilityChange);

		return () => {
			clearInterval(timer);
			document.removeEventListener('visibilitychange', onVisibilityChange);
		};
	});

	return {
		get intervalSeconds() {
			return intervalSeconds;
		},
		get secondsLeft() {
			return secondsLeft;
		},
		get paused() {
			return paused;
		},
		get refreshing() {
			return refreshing;
		},
		get lastUpdated() {
			return lastUpdated;
		},
		refreshNow,
		togglePause
	};
}
