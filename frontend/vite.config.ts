import adapter from '@sveltejs/adapter-node';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

export default defineConfig({
	plugins: [
		sveltekit({
			compilerOptions: {
				// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},

			// adapter-node produces a standalone Node server used by the Docker image.
			adapter: adapter(),
			// Inline small CSS chunks (< 32 KiB) into <head> to eliminate render-blocking
			// stylesheet round-trips on initial paint (FCP/LCP).
			inlineStyleThreshold: 32768
		})
	]
});
