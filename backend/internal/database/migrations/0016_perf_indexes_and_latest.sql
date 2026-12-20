CREATE TABLE IF NOT EXISTS network_interface_latest (
    device_id BIGINT UNSIGNED NOT NULL,
    interface_name VARCHAR(128) NOT NULL,
    recorded_at DATETIME(3) NOT NULL,
    in_octets BIGINT UNSIGNED NULL,
    out_octets BIGINT UNSIGNED NULL,
    rx_bps BIGINT UNSIGNED NULL,
    tx_bps BIGINT UNSIGNED NULL,
    oper_status VARCHAR(16) NULL,
    caller_id VARCHAR(64) NOT NULL DEFAULT '',
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (device_id, interface_name),
    KEY idx_if_latest_recorded (recorded_at),
    CONSTRAINT fk_if_latest_device
        FOREIGN KEY (device_id) REFERENCES rtrwnet_devices (id)
        ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO network_interface_latest (
    device_id, interface_name, recorded_at,
    in_octets, out_octets, rx_bps, tx_bps, oper_status, caller_id
)
SELECT m.device_id, m.interface_name, m.recorded_at,
       m.in_octets, m.out_octets, m.rx_bps, m.tx_bps, m.oper_status, m.caller_id
FROM network_interface_metrics m
INNER JOIN (
    SELECT device_id, interface_name, MAX(recorded_at) AS latest_at
    FROM network_interface_metrics
    GROUP BY device_id, interface_name
) latest
  ON m.device_id = latest.device_id
 AND m.interface_name = latest.interface_name
 AND m.recorded_at = latest.latest_at
ORDER BY m.id ASC
ON DUPLICATE KEY UPDATE
    recorded_at = VALUES(recorded_at),
    in_octets = VALUES(in_octets),
    out_octets = VALUES(out_octets),
    rx_bps = VALUES(rx_bps),
    tx_bps = VALUES(tx_bps),
    oper_status = VALUES(oper_status),
    caller_id = IF(VALUES(caller_id) <> '', VALUES(caller_id), network_interface_latest.caller_id);

CREATE INDEX IF NOT EXISTS idx_network_metrics_time
    ON network_metrics (recorded_at, rx_bps, tx_bps);

CREATE INDEX IF NOT EXISTS idx_network_metrics_device_id
    ON network_metrics (device_id, id);

CREATE INDEX IF NOT EXISTS idx_ping_checks_device_target_id
    ON ping_checks (device_id, target_key, id);

CREATE INDEX IF NOT EXISTS idx_alerts_log_time_type
    ON alerts_log (created_at, subject_type, status);
