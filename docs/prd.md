# PRD — RT/RWNet Monitor SaaS

## 1. Ringkasan
Platform monitoring jaringan berbasis SNMP untuk pemilik usaha RT/RWNet guna mendeteksi downtime dan degradasi bandwidth secara real-time. MVP fokus pada visualisasi status perangkat, pengumpulan metrik trafik, dan notifikasi otomatis via WhatsApp saat anomali terjadi.

## 2. Target Pengguna
*   **Pemilik Usaha ISP Lokal:** Administrator teknis yang membutuhkan visibilitas instan terhadap kesehatan router/switch tanpa akses SSH kompleks.
*   **Operator Jaringan:** Tim support yang merespons tiket gangguan berdasarkan alert sistem.

## 3. Fitur Utama
1.  **Device Registry & Management:** CRUD perangkat (Router/Switch) dengan konfigurasi IP, Community String SNMP, dan tipe perangkat.
2.  **SNMP Collector Engine:** Daemon Go yang melakukan polling berkala (interval configurable) ke perangkat target menggunakan protokol SNMP v2c/v3 untuk mengambil CPU, RAM, Interface Up/Down, dan Throughput.
3.  **Real-time Dashboard (SvelteKit):** Tampilan grid status perangkat dengan indikator warna (Hijau/Kuning/Merah), grafik historis bandwidth, dan daftar perangkat offline.
4.  **Alerting System:** Aturan threshold dinamis (misal: packet loss > 5% atau device unreachable). Trigger mengirim pesan terstruktur ke grup atau nomor admin via API WhatsApp Gateway.
5.  **Historical Metrics Storage:** Penyimpanan data mentah di MariaDB dengan retensi kebijakan (misal: raw data 7 hari, agregat per jam 90 hari).

tambahan fitur :
1. mikrotik , konek via api atau http
2. olt via snmp 
3. di halaman dashboard terdapat traffict troughput
4. kualias latency dan ping ke dns public, youtube, tiktok, whatsapp, facebook, dll dari sisi mikrotik
5. daftar perangkat onu di setiap pon olt dan dapat diberi nama alias
6. terdapat fitur mapping jalur ftth dan htb , bisa tarik garis manual , bisa menambahkan join closure, tiang, odp, odc, perangkat olt, perangkat mikrotik, perangkat cpe pelanggan dimana terhubung ke pppoe pelanggan, monitoring jalur on off secara realtime

## 4. Relasi Fitur
*   Frontend (SvelteKit) —REST API→ Backend (Go + Gin)
*   Backend (Go + Gin) —Command/Config→ Network Collector
*   Network Collector —SNMP Protocol→ Physical Devices
*   Network Collector —Write→ `network_metrics` (MariaDB)
*   Alert Engine —Read→ `network_metrics` & `rtrwnet_devices`
*   Alert Engine —Webhook/API→ WhatsApp Gateway

## 5. Data Model (konsep tabel/entitas)
*   **`users`**: `id`, `email`, `password_hash`, `wa_number`.
*   **`rtrwnet_devices`**: `id`, `user_id`, `name`, `ip_address`, `snmp_community`, `status` (online/offline), `last_seen_at`.
*   **`network_metrics`**: `id`, `device_id`, `timestamp`, `cpu_usage`, `mem_usage`, `if_in_octets`, `if_out_octets`, `packet_loss`.
*   **`alerts_log`**: `id`, `device_id`, `metric_type`, `subject_type` (`onu`/`interface`), `subject_key`, `subject_name`, `status` (`online`/`offline`), `message`, `sent_to_wa`, `sent_at`, `error_message`, `created_at`.
*   **`whatsapp_settings`**: `id`, `token`, `group_id`, `updated_at` — konfigurasi gateway Fonnte dari dashboard, dibaca ulang oleh collector setiap pengiriman.

## 6. Infrastruktur & Integrasi
*   **Stack:** SvelteKit (Frontend), Go + Gin (Backend/API), MariaDB (Database).
*   **Deployment:** VPS Linux (Ubuntu 22.04 LTS) dengan Docker Compose untuk isolasi service (web, api, worker-collector, db).
*   **Integrasi Eksternal:** Provider WhatsApp Business API atau gateway pihak ketiga (misal: Fonnte/Wablas) untuk pengiriman notifikasi.
*   **Protokol:** SNMP Agent pada perangkat target harus aktif dan port UDP 161 terbuka.

## 7. List Tugas
1.  Setup repo monorepo (frontend/backend) dan Dockerfile dasar.
2.  Implementasi skema database MariaDB dan migrasi awal.
3.  Bangun modul CRUD Device di Go Backend dengan validasi input.
4.  Kembangkan Worker SNMP Collector di Go (library `gosnmp`) dengan scheduler interval.
5.  Buat endpoint REST API untuk fetch metrics terbaru dan history.
6.  Desain UI Dashboard SvelteKit: Tabel status device dan Chart.js untuk bandwidth.
7.  ~~Implementasi Logika Alert Engine: transisi online/offline ONU dan interface.~~ (selesai)
8.  ~~Integrasi API WhatsApp Gateway untuk kirim pesan teks sederhana.~~ (selesai)
9.  Testing end-to-end: Simulasi device down dan verifikasi notifikasi WA.