CREATE TABLE IF NOT EXISTS daily_device_rollups (
    day_date DATE NOT NULL,
    device_id BIGINT UNSIGNED NOT NULL,
    sample_count INT UNSIGNED NOT NULL DEFAULT 0,
    reachable_count INT UNSIGNED NOT NULL DEFAULT 0,
    avg_latency_ms DOUBLE NULL,
    max_latency_ms DOUBLE NULL,
    avg_packet_loss DOUBLE NULL,
    avg_rx_bps BIGINT UNSIGNED NULL,
    max_rx_bps BIGINT UNSIGNED NULL,
    avg_tx_bps BIGINT UNSIGNED NULL,
    max_tx_bps BIGINT UNSIGNED NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (day_date, device_id),
    KEY idx_daily_device_dev_day (device_id, day_date),
    CONSTRAINT fk_daily_device_rollup
        FOREIGN KEY (device_id) REFERENCES rtrwnet_devices (id)
        ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS daily_ping_rollups (
    day_date DATE NOT NULL,
    device_id BIGINT UNSIGNED NOT NULL,
    target_key VARCHAR(64) NOT NULL,
    target_name VARCHAR(128) NOT NULL DEFAULT '',
    target_host VARCHAR(128) NOT NULL DEFAULT '',
    check_count INT UNSIGNED NOT NULL DEFAULT 0,
    reachable_count INT UNSIGNED NOT NULL DEFAULT 0,
    avg_latency_ms DOUBLE NULL,
    max_latency_ms DOUBLE NULL,
    avg_packet_loss DOUBLE NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (day_date, device_id, target_key),
    KEY idx_daily_ping_dev_day (device_id, day_date),
    CONSTRAINT fk_daily_ping_rollup
        FOREIGN KEY (device_id) REFERENCES rtrwnet_devices (id)
        ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS daily_subscriber_rollups (
    day_date DATE NOT NULL,
    device_id BIGINT UNSIGNED NOT NULL,
    sample_count INT UNSIGNED NOT NULL DEFAULT 0,
    avg_pppoe DOUBLE NOT NULL DEFAULT 0,
    max_pppoe INT UNSIGNED NOT NULL DEFAULT 0,
    avg_hotspot DOUBLE NOT NULL DEFAULT 0,
    max_hotspot INT UNSIGNED NOT NULL DEFAULT 0,
    avg_total DOUBLE NOT NULL DEFAULT 0,
    max_total INT UNSIGNED NOT NULL DEFAULT 0,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (day_date, device_id),
    KEY idx_daily_sub_dev_day (device_id, day_date),
    CONSTRAINT fk_daily_sub_rollup
        FOREIGN KEY (device_id) REFERENCES rtrwnet_devices (id)
        ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS noc_tasks (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    title VARCHAR(180) NOT NULL,
    description TEXT NULL,
    status ENUM('backlog', 'todo', 'in_progress', 'done') NOT NULL DEFAULT 'todo',
    priority ENUM('low', 'medium', 'high', 'critical') NOT NULL DEFAULT 'medium',
    category ENUM('outage', 'optical', 'maintenance', 'installation', 'other') NOT NULL DEFAULT 'outage',
    device_id BIGINT UNSIGNED NULL,
    subject_name VARCHAR(190) NOT NULL DEFAULT '',
    assignee_id BIGINT UNSIGNED NULL,
    created_by BIGINT UNSIGNED NULL,
    due_at DATETIME NULL,
    resolution_note TEXT NULL,
    completed_at DATETIME NULL,
    position INT NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY idx_noc_tasks_status_pos (status, position, id),
    KEY idx_noc_tasks_assignee (assignee_id, status),
    KEY idx_noc_tasks_due (due_at, status),
    KEY idx_noc_tasks_created (created_at, status),
    CONSTRAINT fk_noc_tasks_device
        FOREIGN KEY (device_id) REFERENCES rtrwnet_devices (id)
        ON DELETE SET NULL,
    CONSTRAINT fk_noc_tasks_assignee
        FOREIGN KEY (assignee_id) REFERENCES users (id)
        ON DELETE SET NULL,
    CONSTRAINT fk_noc_tasks_creator
        FOREIGN KEY (created_by) REFERENCES users (id)
        ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO daily_device_rollups (
    day_date, device_id, sample_count, reachable_count,
    avg_latency_ms, max_latency_ms, avg_packet_loss,
    avg_rx_bps, max_rx_bps, avg_tx_bps, max_tx_bps
)
SELECT DATE(recorded_at + INTERVAL 7 HOUR) AS day_date,
       device_id,
       COUNT(*) AS sample_count,
       SUM(CASE WHEN reachable THEN 1 ELSE 0 END) AS reachable_count,
       AVG(latency_ms) AS avg_latency_ms,
       MAX(latency_ms) AS max_latency_ms,
       AVG(packet_loss) AS avg_packet_loss,
       CAST(AVG(rx_bps) AS UNSIGNED) AS avg_rx_bps,
       MAX(rx_bps) AS max_rx_bps,
       CAST(AVG(tx_bps) AS UNSIGNED) AS avg_tx_bps,
       MAX(tx_bps) AS max_tx_bps
FROM network_metrics
GROUP BY DATE(recorded_at + INTERVAL 7 HOUR), device_id
ON DUPLICATE KEY UPDATE
    sample_count = VALUES(sample_count),
    reachable_count = VALUES(reachable_count),
    avg_latency_ms = VALUES(avg_latency_ms),
    max_latency_ms = VALUES(max_latency_ms),
    avg_packet_loss = VALUES(avg_packet_loss),
    avg_rx_bps = VALUES(avg_rx_bps),
    max_rx_bps = VALUES(max_rx_bps),
    avg_tx_bps = VALUES(avg_tx_bps),
    max_tx_bps = VALUES(max_tx_bps);

INSERT INTO daily_ping_rollups (
    day_date, device_id, target_key, target_name, target_host,
    check_count, reachable_count, avg_latency_ms, max_latency_ms, avg_packet_loss
)
SELECT DATE(recorded_at + INTERVAL 7 HOUR) AS day_date,
       device_id,
       target_key,
       MAX(target_name) AS target_name,
       MAX(target_host) AS target_host,
       COUNT(*) AS check_count,
       SUM(CASE WHEN reachable THEN 1 ELSE 0 END) AS reachable_count,
       AVG(avg_latency_ms) AS avg_latency_ms,
       MAX(max_latency_ms) AS max_latency_ms,
       AVG(packet_loss) AS avg_packet_loss
FROM ping_checks
GROUP BY DATE(recorded_at + INTERVAL 7 HOUR), device_id, target_key
ON DUPLICATE KEY UPDATE
    target_name = VALUES(target_name),
    target_host = VALUES(target_host),
    check_count = VALUES(check_count),
    reachable_count = VALUES(reachable_count),
    avg_latency_ms = VALUES(avg_latency_ms),
    max_latency_ms = VALUES(max_latency_ms),
    avg_packet_loss = VALUES(avg_packet_loss);

INSERT INTO daily_subscriber_rollups (
    day_date, device_id, sample_count,
    avg_pppoe, max_pppoe, avg_hotspot, max_hotspot, avg_total, max_total
)
SELECT DATE(recorded_at + INTERVAL 7 HOUR) AS day_date,
       device_id,
       COUNT(*) AS sample_count,
       AVG(pppoe_count) AS avg_pppoe,
       MAX(pppoe_count) AS max_pppoe,
       AVG(hotspot_count) AS avg_hotspot,
       MAX(hotspot_count) AS max_hotspot,
       AVG(total_count) AS avg_total,
       MAX(total_count) AS max_total
FROM subscriber_counts
GROUP BY DATE(recorded_at + INTERVAL 7 HOUR), device_id
ON DUPLICATE KEY UPDATE
    sample_count = VALUES(sample_count),
    avg_pppoe = VALUES(avg_pppoe),
    max_pppoe = VALUES(max_pppoe),
    avg_hotspot = VALUES(avg_hotspot),
    max_hotspot = VALUES(max_hotspot),
    avg_total = VALUES(avg_total),
    max_total = VALUES(max_total);

INSERT INTO permissions (code, name, group_name, description) VALUES
    ('reports.view', 'Lihat Laporan NOC', 'Monitoring', 'Melihat, mengekspor CSV/PDF, dan mengirim ringkasan laporan kualitas jaringan NOC.'),
    ('tasks.view', 'Lihat Tugas NOC', 'Monitoring', 'Melihat board Kanban dan daftar tugas operasional NOC.'),
    ('tasks.manage', 'Kelola Tugas NOC', 'Monitoring', 'Membuat, mengubah, memindahkan status, dan menghapus tugas NOC.')
ON DUPLICATE KEY UPDATE
    name = VALUES(name),
    group_name = VALUES(group_name),
    description = VALUES(description);

INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
JOIN permissions p ON p.code IN ('reports.view', 'tasks.view', 'tasks.manage')
WHERE r.slug IN ('admin', 'operator');

INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
JOIN permissions p ON p.code IN ('reports.view', 'tasks.view')
WHERE r.slug = 'viewer';
