# Peta Fitur & Arsitektur: saya ingin membuat aplikasi  sass monitoring jaringan rtrwne

## Diagram Alur Arsitektur (Mermaid)

```mermaid
flowchart TD
  %% Nodes
  frontend["SvelteKit UI"]:::module
  backend["Go + Gin API"]:::module
  collector["Network Collector"]:::module
  alerting["Alert Engine"]:::module
  metrics["network_metrics"]:::entity
  iface_metrics["network_interface_metrics"]:::entity
  onus["olt_onus"]:::entity
  alerts["alerts_log"]:::entity
  wa_settings["whatsapp_settings"]:::entity
  devices["rtrwnet_devices"]:::entity
  snmp["SNMP Protocol"]:::integration
  mikrotik["MikroTik API / HTTP"]:::integration
  wa["WhatsApp Gateway"]:::integration

  %% Edges / Relations
  frontend -->|memanggil| backend
  backend -->|mengatur| collector
  collector -->|menggunakan| snmp
  backend -->|uji koneksi| mikrotik
  collector -->|menyimpan di| metrics
  collector -->|menyimpan status port| iface_metrics
  collector -->|sinkronisasi ONU| onus
  backend -->|kelola| devices
  backend -->|menyimpan pengaturan WA| wa_settings
  alerting -->|membaca token/grup| wa_settings
  alerting -->|membaca status| metrics
  alerting -->|membaca status port| iface_metrics
  alerting -->|membaca status ONU| onus
  alerting -->|mencatat| alerts
  alerting -->|mengirim notifikasi| wa

  %% Visual Styling
  classDef module fill:#3b82f6,stroke:#1d4ed8,color:#ffffff,stroke-width:2px;
  classDef entity fill:#6366f1,stroke:#4338ca,color:#ffffff,stroke-width:2px;
  classDef integration fill:#f59e0b,stroke:#d97706,color:#ffffff,stroke-width:2px;
```

## Daftar Modul & Entitas
- **SvelteKit UI** (Modul)
- **Go + Gin API** (Modul)
- **Network Collector** (Modul)
- **Alert Engine** (Modul)
- **network_metrics** (Basis Data / Entitas)
- **network_interface_metrics** (Basis Data / Entitas)
- **olt_onus** (Basis Data / Entitas)
- **alerts_log** (Basis Data / Entitas)
- **whatsapp_settings** (Basis Data / Entitas)
- **rtrwnet_devices** (Basis Data / Entitas)
- **SNMP Protocol** (Integrasi Eksternal)
- **MikroTik API / HTTP** (Integrasi Eksternal)
- **WhatsApp Gateway** (Integrasi Eksternal)
