-- Daily rollup table for physical interface throughput (3-year retention) so
-- NOC reports can filter traffic by physical interface across custom ranges,
-- monthly, and yearly periods even after raw interface metrics are pruned.

CREATE TABLE IF NOT EXISTS daily_interface_rollups (
    day_date DATE NOT NULL,
    device_id BIGINT UNSIGNED NOT NULL,
    interface_name VARCHAR(128) NOT NULL,
    sample_count INT NOT NULL DEFAULT 0,
    avg_rx_bps BIGINT UNSIGNED NOT NULL DEFAULT 0,
    max_rx_bps BIGINT UNSIGNED NOT NULL DEFAULT 0,
    avg_tx_bps BIGINT UNSIGNED NOT NULL DEFAULT 0,
    max_tx_bps BIGINT UNSIGNED NOT NULL DEFAULT 0,
    PRIMARY KEY (day_date, device_id, interface_name),
    KEY idx_daily_if_rollups_dev_if_day (device_id, interface_name, day_date),
    CONSTRAINT fk_daily_if_rollups_device FOREIGN KEY (device_id) REFERENCES rtrwnet_devices(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Backfill physical interfaces from existing network_interface_metrics (WIB-aligned).
INSERT INTO daily_interface_rollups (
    day_date, device_id, interface_name, sample_count,
    avg_rx_bps, max_rx_bps, avg_tx_bps, max_tx_bps
)
SELECT DATE(recorded_at + INTERVAL 7 HOUR) AS day_date,
       device_id,
       interface_name,
       COUNT(*) AS sample_count,
       CAST(AVG(COALESCE(rx_bps, 0)) AS UNSIGNED) AS avg_rx_bps,
       MAX(COALESCE(rx_bps, 0)) AS max_rx_bps,
       CAST(AVG(COALESCE(tx_bps, 0)) AS UNSIGNED) AS avg_tx_bps,
       MAX(COALESCE(tx_bps, 0)) AS max_tx_bps
FROM network_interface_metrics
WHERE (
        LOWER(interface_name) LIKE 'ether%'
     OR LOWER(interface_name) LIKE 'sfp%'
     OR LOWER(interface_name) LIKE 'qsfp%'
     OR LOWER(interface_name) LIKE 'combo%'
     OR LOWER(interface_name) LIKE 'ge%'
     OR LOWER(interface_name) LIKE 'xge%'
     OR LOWER(interface_name) LIKE 'gpon%'
     OR LOWER(interface_name) LIKE 'epon%'
     OR LOWER(interface_name) LIKE 'pon%'
     OR LOWER(interface_name) LIKE 'eth%'
     OR LOWER(interface_name) LIKE 'wlan%'
     OR LOWER(interface_name) LIKE 'wifi%'
     OR LOWER(interface_name) LIKE 'gigabit%'
     OR LOWER(interface_name) LIKE 'fastethernet%'
     OR LOWER(interface_name) LIKE 'tengig%'
     OR LOWER(interface_name) LIKE 'port%'
      )
  AND LOWER(interface_name) NOT LIKE '<pppoe-%'
  AND LOWER(interface_name) NOT LIKE 'pppoe-%'
  AND LOWER(interface_name) NOT LIKE 'vlan%'
  AND LOWER(interface_name) NOT LIKE 'bridge%'
  AND LOWER(interface_name) NOT LIKE '%vpn%'
  AND LOWER(interface_name) NOT LIKE 'lo%'
GROUP BY DATE(recorded_at + INTERVAL 7 HOUR), device_id, interface_name
ON DUPLICATE KEY UPDATE
    sample_count = VALUES(sample_count),
    avg_rx_bps = VALUES(avg_rx_bps),
    max_rx_bps = VALUES(max_rx_bps),
    avg_tx_bps = VALUES(avg_tx_bps),
    max_tx_bps = VALUES(max_tx_bps);
