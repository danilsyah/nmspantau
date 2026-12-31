ALTER TABLE daily_device_rollups
    ADD COLUMN down_count INT UNSIGNED NOT NULL DEFAULT 0 AFTER reachable_count,
    ADD COLUMN downtime_seconds INT UNSIGNED NOT NULL DEFAULT 0 AFTER down_count;

-- Fallback estimate for historical rollup days whose raw network_metrics were
-- already pruned (30s default collector interval).
UPDATE daily_device_rollups
SET down_count = CASE WHEN sample_count > reachable_count THEN 1 ELSE 0 END,
    downtime_seconds = CASE
        WHEN sample_count > reachable_count THEN (sample_count - reachable_count) * 30
        ELSE 0
    END
WHERE sample_count > reachable_count;

-- Exact backfill from still-available raw network_metrics using contiguous
-- offline episodes and inter-sample durations (capped at 120s per gap).
INSERT INTO daily_device_rollups (
    day_date, device_id, sample_count, reachable_count,
    down_count, downtime_seconds,
    avg_latency_ms, max_latency_ms, avg_packet_loss,
    avg_rx_bps, max_rx_bps, avg_tx_bps, max_tx_bps
)
WITH ordered AS (
    SELECT
        device_id,
        recorded_at,
        DATE(recorded_at + INTERVAL 7 HOUR) AS day_date,
        reachable,
        latency_ms,
        packet_loss,
        rx_bps,
        tx_bps,
        LAG(reachable) OVER (PARTITION BY device_id ORDER BY recorded_at ASC, id ASC) AS prev_reachable,
        LEAD(recorded_at) OVER (PARTITION BY device_id ORDER BY recorded_at ASC, id ASC) AS next_recorded_at
    FROM network_metrics
)
SELECT
    day_date,
    device_id,
    COUNT(*) AS sample_count,
    SUM(CASE WHEN reachable THEN 1 ELSE 0 END) AS reachable_count,
    SUM(CASE WHEN reachable = 0 AND (prev_reachable IS NULL OR prev_reachable = 1) THEN 1 ELSE 0 END) AS down_count,
    SUM(CASE WHEN reachable = 0 THEN LEAST(GREATEST(COALESCE(TIMESTAMPDIFF(SECOND, recorded_at, next_recorded_at), 30), 1), 120) ELSE 0 END) AS downtime_seconds,
    AVG(latency_ms) AS avg_latency_ms,
    MAX(latency_ms) AS max_latency_ms,
    AVG(packet_loss) AS avg_packet_loss,
    CAST(AVG(rx_bps) AS UNSIGNED) AS avg_rx_bps,
    MAX(rx_bps) AS max_rx_bps,
    CAST(AVG(tx_bps) AS UNSIGNED) AS avg_tx_bps,
    MAX(tx_bps) AS max_tx_bps
FROM ordered
GROUP BY day_date, device_id
ON DUPLICATE KEY UPDATE
    down_count = VALUES(down_count),
    downtime_seconds = VALUES(downtime_seconds);
