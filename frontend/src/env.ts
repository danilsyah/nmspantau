import { defineEnvVars } from '@sveltejs/kit/env';

export const variables = defineEnvVars({
	API_BASE_URL: {
		schema: (value) => value ?? 'http://127.0.0.1:8080',
		description: 'Base URL of the Go API used by server-side loads and actions.'
	}
});
