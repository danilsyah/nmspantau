# Panduan Deploy ke Server Ubuntu dengan Docker

Panduan ini menjelaskan cara menjalankan **Jaringanku NMS** di server Ubuntu (22.04 / 24.04) menggunakan pre-built Docker image dari GitHub Container Registry (GHCR), tanpa perlu melakukan build atau clone seluruh source code di server.

## 1. Pasang Docker & Docker Compose

Jika server Ubuntu belum memiliki Docker Engine dan plugin Docker Compose v2, pasang terlebih dahulu:

```bash
sudo apt update
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker "$USER"
```

Logout lalu login kembali (atau jalankan `newgrp docker`), lalu verifikasi:

```bash
docker --version
docker compose version
```

## 2. Siapkan Folder & File Konfigurasi

Unduh `docker-compose.prod.yml` dan `.env.example` langsung dari repository:

```bash
mkdir -p ~/nmspantau
cd ~/nmspantau

curl -fsSLO https://raw.githubusercontent.com/danilsyah/nmspantau/main/docker-compose.prod.yml
curl -fsSLO https://raw.githubusercontent.com/danilsyah/nmspantau/main/.env.example
cp .env.example .env
```

## 3. Konfigurasi `.env`

Edit file `.env`:

```bash
nano .env
```

Minimal sesuaikan variabel berikut:

```env
MARIADB_DATABASE=rtrwnet
MARIADB_USER=rtrwnet
MARIADB_PASSWORD=ganti_password_db_yang_kuat
MARIADB_ROOT_PASSWORD=ganti_password_root_yang_kuat

API_PORT=8080
WEB_PORT=3000

# WAJIB cocok dengan URL yang dibuka di browser (untuk proteksi CSRF SvelteKit)
# Contoh pakai IP server: http://IP_SERVER:3000
# Contoh pakai domain HTTPS: https://nms.domainanda.com
WEB_ORIGIN=http://IP_SERVER_ANDA:3000

# Akun administrator awal (dibuat hanya saat tabel pengguna masih kosong)
ADMIN_EMAIL=admin@domainanda.com
ADMIN_PASSWORD=ganti_password_admin_yang_kuat
ADMIN_NAME=Administrator
SESSION_TTL=168h
```

> **Catatan:** Jika `WEB_ORIGIN` tidak sesuai dengan alamat akses di browser, aksi form (login, tambah perangkat, ubah alias ONU, simpan pengaturan notifikasi) akan ditolak oleh proteksi CSRF SvelteKit.
>
> **Penting:** Ganti `ADMIN_PASSWORD` sebelum menjalankan API pertama kali. Akun admin hanya dibuat otomatis saat belum ada pengguna di database, dan password disimpan sebagai hash bcrypt.

## 4. Akses Image GHCR

Workflow GitHub Actions mempublikasikan dua image:
- `ghcr.io/danilsyah/nmspantau-backend:latest` (untuk service `api` dan `collector`)
- `ghcr.io/danilsyah/nmspantau-web:latest` (untuk service `web`)

Jika visibilitas package GHCR masih **Private**, pilih salah satu opsi:
- **Ubah ke Public:** Buka https://github.com/danilsyah?tab=packages → pilih `nmspantau-backend` dan `nmspantau-web` → **Package settings** → **Change visibility** → **Public**.
- **Atau login di server (jika tetap Private):** Buat GitHub Personal Access Token dengan scope `read:packages`, lalu jalankan:
  ```bash
  echo "GHCR_TOKEN_ANDA" | docker login ghcr.io -u danilsyah --password-stdin
  ```

## 5. Pull Image & Jalankan Service

```bash
cd ~/nmspantau
docker compose -f docker-compose.prod.yml pull
docker compose -f docker-compose.prod.yml up -d
```

Periksa status container:

```bash
docker compose -f docker-compose.prod.yml ps
```

Pastikan `nmsjaringanku-db`, `nmsjaringanku-api`, dan `nmsjaringanku-web` berstatus `healthy`, serta `nmsjaringanku-collector` berstatus `Up`.

Untuk melihat log:

```bash
docker compose -f docker-compose.prod.yml logs -f --tail=100
```

## 6. Firewall (UFW)

Jika UFW aktif dan aplikasi diakses langsung lewat port `3000`:

```bash
sudo ufw allow 3000/tcp
```

Port `8080` tidak perlu dibuka ke publik karena container `web` mengakses `api` melalui jaringan internal Docker (`http://api:8080`).

## 7. (Opsional) Domain + HTTPS dengan Nginx

1. Pasang Nginx dan Certbot:
   ```bash
   sudo apt install -y nginx certbot python3-certbot-nginx
   ```
2. Buat file `/etc/nginx/sites-available/nmspantau`:
   ```nginx
   server {
       listen 80;
       server_name nms.domainanda.com;

       location / {
           proxy_pass http://127.0.0.1:3000;
           proxy_http_version 1.1;
           proxy_set_header Host $host;
           proxy_set_header X-Real-IP $remote_addr;
           proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
           proxy_set_header X-Forwarded-Proto $scheme;
       }
   }
   ```
3. Aktifkan konfigurasi dan pasang sertifikat SSL:
   ```bash
   sudo ln -s /etc/nginx/sites-available/nmspantau /etc/nginx/sites-enabled/
   sudo nginx -t && sudo systemctl reload nginx
   sudo certbot --nginx -d nms.domainanda.com
   ```
4. Pastikan `.env` berisi `WEB_ORIGIN=https://nms.domainanda.com`, lalu muat ulang service `web`:
   ```bash
   docker compose -f docker-compose.prod.yml up -d web
   ```

## 8. Update Versi & Backup Database

### Update ke versi terbaru
Setelah GitHub Actions selesai membangun image baru:

```bash
cd ~/nmspantau
docker compose -f docker-compose.prod.yml pull
docker compose -f docker-compose.prod.yml up -d
```

Migrasi skema database MariaDB dijalankan otomatis oleh container `api` saat start.

### Backup database MariaDB

```bash
source ~/nmspantau/.env
docker exec nmsjaringanku-db mariadb-dump \
  -u"$MARIADB_USER" -p"$MARIADB_PASSWORD" "$MARIADB_DATABASE" \
  > "backup_$(date +%F).sql"
```

### Catatan Jaringan Monitoring
Pastikan server Ubuntu dapat menjangkau alamat IP dan port perangkat yang dimonitor (SNMP UDP, MikroTik API/HTTP, maupun IP publik dengan port forwarding NAT). Untuk perangkat yang berada di jaringan lokal terpisah, gunakan tunnel VPN (mis. WireGuard/Tailscale/OpenVPN) atau port forwarding NAT.
