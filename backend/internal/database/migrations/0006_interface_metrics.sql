CREATE TABLE IF NOT EXISTS network_interface_metrics (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    device_id BIGINT UNSIGNED NOT NULL,
    interface_name VARCHAR(128) NOT NULL,
    recorded_at DATETIME(3) NOT NULL,
    in_octets BIGINT UNSIGNED NULL,
    out_octets BIGINT UNSIGNED NULL,
    rx_bps BIGINT UNSIGNED NULL,
    tx_bps BIGINT UNSIGNED NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY idx_if_metrics_device_name_time (device_id, interface_name, recorded_at),
    KEY idx_if_metrics_time (recorded_at),
    CONSTRAINT fk_if_metrics_device FOREIGN KEY (device_id) REFERENCES rtrwnet_devices (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
