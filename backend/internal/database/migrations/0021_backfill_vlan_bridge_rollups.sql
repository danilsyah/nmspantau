-- Backfill VLAN and Bridge interfaces into daily_interface_rollups so NOC
-- reports can filter traffic across physical ports, VLANs, and Bridges.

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
        LOWER(interface_name) LIKE 'vlan%'
     OR LOWER(interface_name) LIKE 'bridge%'
      )
  AND LOWER(interface_name) NOT LIKE '<pppoe-%'
  AND LOWER(interface_name) NOT LIKE 'pppoe-%'
  AND LOWER(interface_name) NOT LIKE '%vpn%'
GROUP BY DATE(recorded_at + INTERVAL 7 HOUR), device_id, interface_name
ON DUPLICATE KEY UPDATE
    sample_count = VALUES(sample_count),
    avg_rx_bps = VALUES(avg_rx_bps),
    max_rx_bps = VALUES(max_rx_bps),
    avg_tx_bps = VALUES(avg_tx_bps),
    max_tx_bps = VALUES(max_tx_bps);
