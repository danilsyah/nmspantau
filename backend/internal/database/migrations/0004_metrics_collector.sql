ALTER TABLE network_metrics
    ADD COLUMN reachable TINYINT(1) NOT NULL DEFAULT 1 AFTER recorded_at,
    ADD COLUMN latency_ms INT UNSIGNED NULL AFTER reachable,
    ADD COLUMN rx_bps BIGINT UNSIGNED NULL AFTER if_out_octets,
    ADD COLUMN tx_bps BIGINT UNSIGNED NULL AFTER rx_bps;
