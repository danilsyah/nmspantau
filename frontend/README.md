# Frontend

SvelteKit + TypeScript untuk dashboard Jaringanku NMS.

```bash
npm install
API_BASE_URL=http://127.0.0.1:8080 npm run dev
```

Perintah lain: `npm run check`, `npm run build`, `npm run lint`, `npm run format`.

Build produksi memakai `@sveltejs/adapter-node` dan dijalankan sebagai service `web` pada `docker-compose.yml` di root repo.
