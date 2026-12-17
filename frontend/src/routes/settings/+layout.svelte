<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	const pathname = $derived(page.url.pathname);
	const isGeneral = $derived(pathname === '/settings');
	const isNotifications = $derived(
		pathname === '/settings/notifications' || pathname.startsWith('/settings/notifications/')
	);
</script>

<nav class="settings-subnav" aria-label="Submenu Pengaturan">
	<a
		class:active={isGeneral}
		href={resolve('/settings')}
		aria-current={isGeneral ? 'page' : undefined}
	>
		Umum &amp; Brand
	</a>
	<a
		class:active={isNotifications}
		href={resolve('/settings/notifications')}
		aria-current={isNotifications ? 'page' : undefined}
	>
		Pengaturan Notifikasi
	</a>
</nav>

{@render children()}
