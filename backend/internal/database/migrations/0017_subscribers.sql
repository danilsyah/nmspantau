CREATE TABLE IF NOT EXISTS subscriber_sessions (
    device_id BIGINT UNSIGNED NOT NULL,
    service_type ENUM('pppoe', 'hotspot') NOT NULL,
    session_key VARCHAR(190) NOT NULL,
    username VARCHAR(128) NOT NULL,
    ip_address VARCHAR(64) NOT NULL DEFAULT '',
    caller_id VARCHAR(64) NOT NULL DEFAULT '',
    uptime_seconds BIGINT UNSIGNED NOT NULL DEFAULT 0,
    started_at DATETIME(3) NOT NULL,
    rx_bps BIGINT UNSIGNED NULL,
    tx_bps BIGINT UNSIGNED NULL,
    recorded_at DATETIME(3) NOT NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (device_id, service_type, session_key),
    KEY idx_sub_sessions_service_uptime (service_type, uptime_seconds),
    KEY idx_sub_sessions_recorded (recorded_at),
    CONSTRAINT fk_sub_sessions_device
        FOREIGN KEY (device_id) REFERENCES rtrwnet_devices (id)
        ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS subscriber_counts (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    device_id BIGINT UNSIGNED NOT NULL,
    recorded_at DATETIME(3) NOT NULL,
    pppoe_count INT UNSIGNED NOT NULL DEFAULT 0,
    hotspot_count INT UNSIGNED NOT NULL DEFAULT 0,
    total_count INT UNSIGNED NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY idx_sub_counts_device_time (device_id, recorded_at),
    KEY idx_sub_counts_time (recorded_at, device_id),
    CONSTRAINT fk_sub_counts_device
        FOREIGN KEY (device_id) REFERENCES rtrwnet_devices (id)
        ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

ALTER TABLE app_settings
    ADD COLUMN IF NOT EXISTS subscriber_drop_enabled TINYINT(1) NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS subscriber_drop_percent TINYINT UNSIGNED NOT NULL DEFAULT 20,
    ADD COLUMN IF NOT EXISTS subscriber_drop_min_sessions INT UNSIGNED NOT NULL DEFAULT 10;

INSERT INTO permissions (code, name, group_name, description) VALUES
    ('subscribers.view', 'Lihat Pelanggan Aktif', 'Monitoring', 'Melihat daftar pelanggan PPPoE & Hotspot aktif, durasi uptime, dan grafik tren.')
ON DUPLICATE KEY UPDATE
    name = VALUES(name),
    group_name = VALUES(group_name),
    description = VALUES(description);

INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
JOIN permissions p ON p.code = 'subscribers.view'
WHERE r.slug IN ('admin', 'operator', 'viewer');
