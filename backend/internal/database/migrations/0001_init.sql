CREATE TABLE IF NOT EXISTS users (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    email VARCHAR(190) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    wa_number VARCHAR(32) NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uq_users_email (email)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS rtrwnet_devices (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    user_id BIGINT UNSIGNED NULL,
    name VARCHAR(120) NOT NULL,
    device_type ENUM('router', 'switch', 'olt', 'onu') NOT NULL DEFAULT 'router',
    ip_address VARCHAR(45) NOT NULL,
    snmp_community VARCHAR(190) NOT NULL,
    snmp_version ENUM('v2c', 'v3') NOT NULL DEFAULT 'v2c',
    snmp_port SMALLINT UNSIGNED NOT NULL DEFAULT 161,
    status ENUM('online', 'offline', 'unknown') NOT NULL DEFAULT 'unknown',
    last_seen_at DATETIME NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uq_rtrwnet_devices_ip (ip_address),
    KEY idx_rtrwnet_devices_status (status),
    CONSTRAINT fk_rtrwnet_devices_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS network_metrics (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    device_id BIGINT UNSIGNED NOT NULL,
    recorded_at DATETIME(3) NOT NULL,
    cpu_usage DECIMAL(5, 2) NULL,
    mem_usage DECIMAL(5, 2) NULL,
    if_in_octets BIGINT UNSIGNED NULL,
    if_out_octets BIGINT UNSIGNED NULL,
    packet_loss DECIMAL(5, 2) NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY idx_network_metrics_device_time (device_id, recorded_at),
    CONSTRAINT fk_network_metrics_device FOREIGN KEY (device_id) REFERENCES rtrwnet_devices (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS alerts_log (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    device_id BIGINT UNSIGNED NOT NULL,
    metric_type VARCHAR(50) NOT NULL,
    threshold_value DECIMAL(12, 2) NULL,
    actual_value DECIMAL(12, 2) NULL,
    sent_to_wa TINYINT(1) NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY idx_alerts_log_device_time (device_id, created_at),
    CONSTRAINT fk_alerts_log_device FOREIGN KEY (device_id) REFERENCES rtrwnet_devices (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
