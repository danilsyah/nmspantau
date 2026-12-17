# Jaringanku NMS

Platform monitoring jaringan RT/RWNet: inventaris perangkat, metrik SNMP, grafik trafik, kualitas ping layanan publik, alert WhatsApp, dan peta jalur FTTH. Tech stack: **SvelteKit**, **Go + Gin**, **MariaDB**.

Fondasi Tahap 1 sudah berjalan sebagai satu vertical slice:

- Monorepo `frontend/` (SvelteKit + adapter-node) dan `backend/` (Go + Gin).
- Skema MariaDB awal + migrasi otomatis saat API start.
- REST API CRUD perangkat dengan validasi input.
- Dashboard ringkasan dan menu **Modul Sistem → Perangkat** untuk mencari, memfilter, mengedit, dan menghapus perangkat.
- Form tambah perangkat berada di halaman terpisah `/devices/new`.
- Uji koneksi SNMP dan MikroTik (RouterOS API / REST HTTP) dari halaman edit perangkat.
- Tahap 2: worker polling periodik SNMP/MikroTik beserta API metrik terbaru dan historis.
- Tahap 3: grafik trafik RX/TX di dashboard (agregat, per perangkat, atau per interface) dan pengukuran kualitas ping (DNS, YouTube, TikTok, WhatsApp, Facebook) langsung dari router MikroTik.
- Tahap 4: notifikasi WhatsApp saat ONU atau interface berubah online/offline, lengkap dengan halaman riwayat `/alerts` dan pengaturan gateway Fonnte di `/settings`.

## Menjalankan

Prasyarat: Docker + Docker Compose.

```bash
cp .env.example .env   # opsional, sudah ada default pengembangan
docker compose up --build -d
```

| Service | URL |
| --- | --- |
| Dashboard | http://localhost:3000 |
| API | http://localhost:8080/api/v1/devices |
| Health check | http://localhost:8080/healthz |
| MariaDB | `localhost:3306` (user `rtrwnet`) |

Halaman web:

| Route | Fungsi |
| --- | --- |
| `/` | Dashboard realtime: status perangkat, grafik trafik (`?device=`, `?iface=`, `?range=1h\|6h\|24h`), dan kesehatan ping (auto-refresh tiap 30 detik) |
| `/devices` | Inventaris perangkat (menu Modul Sistem → Perangkat) |
| `/devices/new` | Form tambah perangkat |
| `/devices/{id}` | Edit, uji koneksi, grafik trafik per interface (`?iface=`, `?range=`), ping per target, dan hapus perangkat |
| `/alerts` | Riwayat notifikasi ONU/interface online-offline beserta status pengiriman WhatsApp (auto-refresh 30 detik) |
| `/settings` | Pengaturan WhatsApp gateway: token Fonnte, ID grup tujuan, dan pesan uji |

Perintah umum:

```bash
make logs     # ikuti log semua service
make ps       # status container
make test     # test backend di container Go
make check    # type-check SvelteKit
make down     # hentikan service
```

Data MariaDB tersimpan di volume `nmsjaringanku_db_data` dan tidak hilang saat `docker compose down`.
Gunakan `docker compose down -v` hanya jika ingin menghapus seluruh data.

## Deploy di Server (Pull Image GHCR)

Setiap push ke branch `main` atau tag `v*` otomatis menjalankan GitHub Actions ([docker-publish.yml](.github/workflows/docker-publish.yml)) untuk menjalankan test/typecheck lalu membangun dan mempublikasikan Docker image ke GitHub Container Registry (GHCR):

- `ghcr.io/danilsyah/nmspantau-backend:latest` (dipakai oleh service `api` dan `collector`)
- `ghcr.io/danilsyah/nmspantau-web:latest` (dipakai oleh service `web`)

Di server produksi, Anda tidak perlu clone source code lengkap atau melakukan build — cukup salin `docker-compose.prod.yml` dan `.env.example` menjadi `.env`, sesuaikan password/domain, lalu jalankan:

```bash
cp .env.example .env
# Edit .env (MARIADB_PASSWORD, MARIADB_ROOT_PASSWORD, WEB_ORIGIN)

docker compose -f docker-compose.prod.yml pull
docker compose -f docker-compose.prod.yml up -d
```

Untuk update versi terbaru di server cukup ulangi:

```bash
docker compose -f docker-compose.prod.yml pull && docker compose -f docker-compose.prod.yml up -d
```

> Catatan: jika package GHCR berstatus *Private*, jalankan `docker login ghcr.io -u danilsyah` dengan GitHub PAT (`read:packages`) terlebih dahulu, atau ubah visibilitas package ke *Public* di tab **Packages** GitHub.
>
> Panduan lengkap instalasi Docker, konfigurasi `.env`, Nginx + HTTPS, dan backup database di server Ubuntu tersedia di [docs/deploy-ubuntu.md](docs/deploy-ubuntu.md).

## API

Semua respons sukses berbentuk `{"data": ...}`. Error berbentuk:

```json
{
  "error": {
    "code": "validation_error",
    "message": "Data perangkat tidak valid.",
    "fields": { "ipAddress": "Alamat IP tidak valid." }
  }
}
```

| Method | Path | Keterangan |
| --- | --- | --- |
| `GET` | `/healthz` | Status API + koneksi database |
| `GET` | `/api/v1/devices` | Daftar perangkat (`?search=` dan `?status=online\|offline\|unknown`) |
| `POST` | `/api/v1/devices` | Tambah perangkat |
| `GET` | `/api/v1/devices/{id}` | Detail perangkat |
| `PUT` | `/api/v1/devices/{id}` | Perbarui perangkat |
| `DELETE` | `/api/v1/devices/{id}` | Hapus perangkat |
| `POST` | `/api/v1/devices/{id}/test-connection` | Uji koneksi SNMP / MikroTik API / HTTP (body opsional untuk menimpa konfigurasi tersimpan) |
| `GET` | `/api/v1/metrics/latest` | Metrik terbaru seluruh perangkat |
| `GET` | `/api/v1/devices/{id}/metrics/latest` | Metrik terbaru untuk satu perangkat |
| `GET` | `/api/v1/devices/{id}/metrics` | Riwayat metrik perangkat (`?range=15m\|1h\|6h\|24h\|7d`, `?from=`, `?to=`, `?limit=`) |
| `GET` | `/api/v1/metrics/traffic` | Trafik agregat seluruh perangkat per timestamp (`?range=`, `?from=`, `?to=`, `?limit=`) |
| `GET` | `/api/v1/interfaces` | Daftar interface semua perangkat beserta laju terakhir |
| `GET` | `/api/v1/devices/{id}/interfaces` | Daftar interface milik satu perangkat |
| `GET` | `/api/v1/devices/{id}/traffic` | Trafik perangkat; `?interface=` memfilter satu interface (`?range=`, `?limit=`) |
| `GET` | `/api/v1/ping/health` | Ringkasan kesehatan per target ping, digabung lintas perangkat (ok/degraded/down/unknown) |
| `GET` | `/api/v1/ping/health/devices` | Kesehatan per target untuk setiap perangkat secara terpisah |
| `GET` | `/api/v1/ping/checks` | Hasil ping terbaru per perangkat dan target |
| `GET` | `/api/v1/devices/{id}/ping` | Riwayat ping satu perangkat (`?range=`, `?from=`, `?to=`, `?limit=`) |
| `GET` | `/api/v1/alerts` | Riwayat notifikasi ONU/interface (`?limit=1..200`, `?deviceId=`, `?source=onu\|interface`, `?status=online\|offline`) |
| `GET` | `/api/v1/settings/whatsapp` | Pengaturan WhatsApp gateway (token disamarkan) |
| `PUT` | `/api/v1/settings/whatsapp` | Simpan token Fonnte dan ID grup; token kosong mempertahankan token tersimpan |
| `POST` | `/api/v1/settings/whatsapp/test` | Kirim pesan uji ke grup tujuan |

Contoh:

```bash
curl -s http://localhost:8080/api/v1/devices

curl -s -X POST http://localhost:8080/api/v1/devices \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "RB-Core-01",
    "deviceType": "router",
    "ipAddress": "10.10.10.1",
    "snmpCommunity": "public",
    "snmpVersion": "v2c",
    "snmpPort": 161
  }'
```

Field perangkat: `name`, `deviceType` (`router`/`switch`/`olt`/`onu`), `connectionType` (`snmp`/`api`/`http`), `ipAddress` (IPv4/IPv6), serta konfigurasi protokol yang dipilih.

- SNMP: `snmpCommunity`, `snmpVersion` (`v2c`/`v3`), `snmpPort`.
- MikroTik API/HTTP: `mikrotikUsername`, `mikrotikPassword`, `mikrotikPort`, `mikrotikUseTls`. Port default: API `8728`, API-SSL `8729`, HTTP `80`, HTTPS `443`.

Contoh perangkat MikroTik via API:

```bash
curl -s -X POST http://localhost:8080/api/v1/devices \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "RB-Core-01",
    "deviceType": "router",
    "connectionType": "api",
    "ipAddress": "10.10.10.1",
    "mikrotikUsername": "monitor",
    "mikrotikPassword": "rahasia",
    "mikrotikPort": 8728,
    "mikrotikUseTls": false
  }'
```

Contoh perangkat MikroTik via HTTP/REST:

```bash
curl -s -X POST http://localhost:8080/api/v1/devices \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "RB-Cabang-02",
    "deviceType": "router",
    "connectionType": "http",
    "ipAddress": "10.10.20.1",
    "mikrotikUsername": "monitor",
    "mikrotikPassword": "rahasia",
    "mikrotikUseTls": true
  }'
```

Uji koneksi SNMP:

```bash
curl -s -X POST http://localhost:8080/api/v1/devices/1/test-connection \
  -H 'Content-Type: application/json' \
  -d '{"ipAddress":"10.10.10.1","snmpCommunity":"public","snmpVersion":"v2c","snmpPort":161}'
```

Uji koneksi MikroTik (password kosong memakai password tersimpan):

```bash
curl -s -X POST http://localhost:8080/api/v1/devices/2/test-connection \
  -H 'Content-Type: application/json' \
  -d '{"mikrotikUsername":"monitor","mikrotikPassword":"","mikrotikUseTls":false}'
```

Respons SNMP berisi `reachable`, `latencyMs`, `message`, dan bila berhasil `sysDescr`, `sysName`, serta `sysUptime`. Respons MikroTik berisi `protocol`, `reachable`, `latencyMs`, `message`, dan bila berhasil `identity`, `version`, `boardName`, `uptime`, serta `cpuLoad`. Percobaan yang gagal tetap mengembalikan HTTP 200 dengan `reachable: false` agar pesan diagnostik bisa ditampilkan. Uji koneksi yang berhasil menandai perangkat `online` dan memperbarui `lastSeenAt`. SNMP v3 belum bisa diuji karena kredensial v3 belum disimpan.

## Trafik & Kualitas Ping

Dashboard menampilkan grafik throughput agregat (RX/TX) dari `network_metrics` dan kartu kesehatan ping. Worker `collector` menjalankan dua polling bersamaan:

- **Collector metrik** (`COLLECTOR_*`): tiap 30 detik mengambil CPU, memori, dan counter tiap interface, lalu menghitung `rx_bps`/`tx_bps` dari selisih counter. Data per interface masuk ke `network_interface_metrics`; totalnya tetap masuk `network_metrics`. Dashboard bisa menampilkan grafik agregat seluruh perangkat, satu perangkat, atau satu interface (pilih **Perangkat** dan **Interface** di kartu trafik; halaman detail perangkat punya pilihan interface sendiri). Nama interface berasal dari `ifName`/`ifDescr` untuk SNMP dan `name` untuk RouterOS. Pada MikroTik, semua interface non-loopback (fisik, bridge, VLAN, VPN, dan session PPPoE) ikut tercatat; karena jumlahnya bisa ratusan, dropdown interface dilengkapi kolom pencarian. Total perangkat tetap memakai agregat physical-port agar bridge/VLAN tidak menghitung ulang trafik port anggotanya.
- **Collector ping** (`PING_*`): tiap 2 menit menjalankan `/ping` pada perangkat MikroTik (API atau REST) ke enam target publik: Google DNS, Cloudflare DNS, YouTube, TikTok, WhatsApp, dan Facebook. Hasilnya (packet loss, latency rata-rata/maksimum) disimpan di `ping_checks`.

Status target dihitung dari hasil terbaru seluruh router: `ok` bila loss < 5% dan latency < 200 ms, `degraded` bila melewati ambang batas atau sebagian router gagal, `down` bila semua router gagal, dan `unknown` bila belum ada sampel. Target dapat disesuaikan lewat `ping.DefaultTargets()` di `backend/internal/ping/ping.go`.

```bash
curl -s http://localhost:8080/api/v1/ping/health
curl -s 'http://localhost:8080/api/v1/metrics/traffic?range=6h'
curl -s 'http://localhost:8080/api/v1/devices/2/ping?range=1h'
```

## Notifikasi ONU & Interface

Worker `alert` berjalan di dalam service `collector`. Setiap `ALERT_INTERVAL` ia membandingkan snapshot status terbaru dengan snapshot sebelumnya:

- **Interface**: `oper_status` terakhir pada `network_interface_metrics`, berasal dari SNMP `ifOperStatus` dan status `running`/`disabled` interface RouterOS. Berlaku untuk semua perangkat SNMP dan MikroTik yang di-polling.
- **ONU**: kolom `status` pada `olt_onus` hasil polling OLT via SNMP.

Setiap transisi `online → offline` atau `offline → online` disimpan ke `alerts_log`, lalu dikirim ke gateway WhatsApp yang kompatibel dengan Fonnte (form `target` + `message`, header `Authorization`). Contoh pesan:

```text
[RT/RWNet] Interface Offline
Perangkat: RB-Core-01
Subjek: ether5
Waktu: 14 Des 2026 10.04 WIB
```

Pengaturan utama dilakukan di halaman **`/settings`**:

1. Salin **token perangkat Fonnte** ke kolom Token Fonnte. Token yang sudah tersimpan ditampilkan dalam bentuk samaran; kosongkan kolom untuk mempertahankannya.
2. Isi **ID grup WhatsApp** tujuan, mis. `1203630xxxxxxxxx@g.us`.
3. Simpan, lalu klik **Kirim pesan uji** untuk memastikan token dan grup sudah benar.

Collector membaca pengaturan dari database pada setiap pengiriman, jadi perubahan token/grup langsung berlaku tanpa restart. Token dan ID grup juga bisa diatur lewat `.env` sebagai fallback apabila pengaturan dashboard masih kosong:

| Variabel | Default | Keterangan |
| --- | --- | --- |
| `ALERT_INTERVAL` | `30s` | Interval pemeriksaan transisi status |
| `ALERT_WA_URL` | `https://api.fonnte.com/send` | Endpoint gateway Fonnte |
| `ALERT_WA_TOKEN` | kosong | Token gateway fallback (header `Authorization`) |
| `ALERT_WA_NUMBERS` | kosong | Target fallback: nomor atau ID grup; pisahkan beberapa target dengan koma |

Catatan:

- Selama token dan target belum dikonfigurasi (dashboard maupun `.env`), pengiriman dinonaktifkan tetapi kejadian tetap tercatat dan tampil di `/alerts`.
- Snapshot pertama setelah worker start hanya dipakai sebagai baseline; restart tidak mengirim ulang status lama.
- Pembacaan `unknown` yang sementara tidak dipakai sebagai perubahan status agar tidak menghasilkan alert palsu.
- Jika gateway gagal, pesan ditandai **Gagal** beserta alasannya. Pengiriman ulang otomatis belum tersedia.
- Alert berbasis perubahan status ONU/interface. Saat perangkat unreachable, status terakhir interface/ONU tidak diperbarui sehingga belum ada alert khusus perangkat down; status perangkat tetap terlihat di dashboard.
- Interface yang dipantau adalah semua interface non-loopback yang dikumpulkan collector, termasuk bridge/VLAN/PPPoE dinamis di MikroTik. Interface dinamis dapat membuat notifikasi cukup ramai; penyaringan interface dapat ditambahkan pada iterasi berikutnya.

Contoh query:

```bash
curl -s 'http://localhost:8080/api/v1/alerts?limit=20'
curl -s 'http://localhost:8080/api/v1/alerts?source=interface&status=offline&limit=50'
```

## Struktur

```text
.
├── backend/
│   ├── cmd/
│   │   ├── api/                  # entrypoint HTTP server
│   │   └── collector/            # worker polling periodik SNMP & MikroTik
│   └── internal/
│       ├── alert/                # deteksi transisi ONU/interface + notifier WhatsApp
│       ├── collector/            # poller SNMP/MikroTik & worker scheduler
│       ├── config/               # konfigurasi dari environment
│       ├── database/             # koneksi + runner migrasi
│       │   └── migrations/       # file SQL berurutan
│       ├── device/               # model, validasi, store MariaDB
│       ├── metrics/              # model, kalkulasi throughput, store metrik & interface
│       ├── oltonu/               # polling, store, dan status ONU OLT
│       ├── snmpcheck/            # probe SNMP GET sekali jalan
│       ├── mikrotikcheck/        # probe RouterOS API + REST HTTP
│       ├── ping/                 # probe RouterOS /ping, store, worker, health
│       ├── wagateway/            # pengaturan token/grup Fonnte + client pengiriman
│       └── httpapi/              # router, handler, test
├── frontend/
│   └── src/
│       ├── lib/
│       │   ├── components/       # form perangkat, tabel ONU, grafik trafik
│       │   └── server/           # API client server-side
│       └── routes/
│           ├── +page.*           # dashboard
│           ├── alerts/           # riwayat notifikasi WhatsApp
│           ├── devices/          # daftar, tambah, edit perangkat
│           ├── onus/             # monitoring ONU seluruh OLT
│           └── settings/         # pengaturan WhatsApp gateway
├── docs/                         # PRD, arsitektur, feature map
└── docker-compose.yml
```

Migrasi dijalankan otomatis oleh API saat start dan dicatat di tabel `schema_migrations`. Tambahkan migrasi baru sebagai `backend/internal/database/migrations/NNNN_*.sql`; file diterapkan berdasarkan urutan nama.

## Catatan Tahap 1

- `snmp_community` dan `mikrotik_password` masih disimpan sebagai teks biasa. Enkripsi/secret manager perlu ditambahkan sebelum produksi.
- `rtrwnet_devices.user_id` sudah tersedia tetapi masih `NULL` karena autentikasi/multi-tenant belum masuk tahap ini.
- Alamat IP unik secara global untuk sementara; unique constraint akan disesuaikan saat kepemilikan per user aktif.
- Uji koneksi HTTPS/API-SSL memakai sertifikat RouterOS self-signed, sehingga verifikasi sertifikat dilewati. Ganti sertifikat perangkat atau tambahkan opsi CA sebelum produksi.
- Status perangkat juga berubah menjadi `online` setelah uji koneksi berhasil; pada tahap ini worker belum berjalan (label "belum terpantau" dipakai sebelum polling pertama).
- Tabel `network_metrics`, `network_interface_metrics`, `olt_onus`, dan `alerts_log` dipakai oleh collector dan alert engine.

## Pembaruan Realtime Dashboard

Dashboard tidak perlu di-refresh manual. Sisi klien menjalankan timer 1 detik yang memanggil `refreshAll()` dari SvelteKit tiap 30 detik (matching `COLLECTOR_INTERVAL`), sehingga `load` server berjalan ulang dan grafik trafik + kartu ping langsung terisi data terbaru. Refresh juga dipicu saat tab browser kembali aktif. Tombol **Refresh sekarang** memaksa pembaruan, tombol **Jeda** menghentikan auto-refresh sementara. Filter perangkat/interface dan rentang waktu tetap terjaga karena URL dipertahankan saat `load` dijalankan ulang.

## Catatan Tahap 3

- Pengukuran ping hanya berjalan pada perangkat dengan koneksi `api` atau `http` (MikroTik). Perangkat SNMP tetap masuk grafik trafik tetapi tidak masuk kartu kesehatan ping.
- Nama host target bersifat statis di kode; CRUD target dan threshold per user belum tersedia.
- Sertifikat self-signed RouterOS tetap dilewati untuk API-SSL/HTTPS, sama seperti uji koneksi.
- Data `ping_checks` dan `network_interface_metrics` mengikuti retensi collector (`COLLECTOR_RETENTION_DAYS`, default 7 hari) dan dihapus otomatis oleh worker.
- Sampel interface pertama setelah worker restart belum punya counter pembanding, sehingga `rx_bps`/`tx_bps`-nya `null`; grafik mulai terisi setelah polling berikutnya.

## Roadmap

1. ~~Fondasi monorepo, database, dan CRUD perangkat~~ (selesai)
2. ~~Worker SNMP collector + endpoint metrik terbaru/historis~~ (selesai)
3. ~~Dashboard trafik dan kesehatan latency/ping~~ (selesai)
4. ~~Alert engine + integrasi WhatsApp gateway~~ (selesai)
5. Inventaris ONU per PON dan pemetaan jalur FTTH
