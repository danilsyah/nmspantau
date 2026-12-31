-- Recalculate daily_device_rollups down_count and downtime_seconds so only
-- confirmed device-down episodes (>= 3 consecutive failed polls, ~90 seconds)
-- are counted, filtering out 1-2 poll transient SNMP timeouts.

-- For historical dates whose raw network_metrics were already pruned:
-- keep confirmed total-outage days (reachable_count = 0), and clear single-poll
-- blip estimates on otherwise reachable days.
UPDATE daily_device_rollups
SET down_count = CASE
        WHEN sample_count > 0 AND reachable_count = 0 THEN 1
        ELSE 0
    END,
    downtime_seconds = CASE
        WHEN sample_count > 0 AND reachable_count = 0 THEN sample_count * 30
        ELSE 0
    END;

-- Exact confirmed-outage backfill for all dates still present in network_metrics.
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
        SUM(CASE WHEN reachable = 1 THEN 1 ELSE 0 END) OVER (PARTITION BY device_id ORDER BY recorded_at ASC, id ASC) AS run_grp,
        LAG(reachable) OVER (PARTITION BY device_id ORDER BY recorded_at ASC, id ASC) AS prev_reachable,
        LEAD(recorded_at) OVER (PARTITION BY device_id ORDER BY recorded_at ASC, id ASC) AS next_recorded_at
    FROM network_metrics
),
run_lengths AS (
    SELECT
        device_id,
        run_grp,
        COUNT(*) AS fail_streak
    FROM ordered
    WHERE reachable = 0
    GROUP BY device_id, run_grp
),
annotated AS (
    SELECT
        o.device_id,
        o.recorded_at,
        o.day_date,
        o.reachable,
        o.latency_ms,
        o.packet_loss,
        o.rx_bps,
        o.tx_bps,
        o.prev_reachable,
        o.next_recorded_at,
        COALESCE(rl.fail_streak, 0) AS fail_streak
    FROM ordered o
    LEFT JOIN run_lengths rl
      ON o.reachable = 0 AND rl.device_id = o.device_id AND rl.run_grp = o.run_grp
)
SELECT
    day_date,
    device_id,
    COUNT(*) AS sample_count,
    SUM(CASE WHEN reachable THEN 1 ELSE 0 END) AS reachable_count,
    SUM(CASE WHEN reachable = 0 AND fail_streak >= 3 AND (prev_reachable IS NULL OR prev_reachable = 1) THEN 1 ELSE 0 END) AS down_count,
    SUM(CASE WHEN reachable = 0 AND fail_streak >= 3 THEN LEAST(GREATEST(COALESCE(TIMESTAMPDIFF(SECOND, recorded_at, next_recorded_at), 30), 1), 120) ELSE 0 END) AS downtime_seconds,
    AVG(latency_ms) AS avg_latency_ms,
    MAX(latency_ms) AS max_latency_ms,
    AVG(packet_loss) AS avg_packet_loss,
    CAST(AVG(rx_bps) AS UNSIGNED) AS avg_rx_bps,
    MAX(rx_bps) AS max_rx_bps,
    CAST(AVG(tx_bps) AS UNSIGNED) AS avg_tx_bps,
    MAX(tx_bps) AS max_tx_bps
FROM annotated
GROUP BY day_date, device_id
ON DUPLICATE KEY UPDATE
    down_count = VALUES(down_count),
    downtime_seconds = VALUES(downtime_seconds);
