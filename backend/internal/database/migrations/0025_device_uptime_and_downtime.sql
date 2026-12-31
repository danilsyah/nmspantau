ALTER TABLE rtrwnet_devices
    ADD COLUMN uptime_seconds BIGINT UNSIGNED NULL DEFAULT NULL AFTER last_seen_at,
    ADD COLUMN status_changed_at DATETIME NULL DEFAULT NULL AFTER uptime_seconds,
    ADD COLUMN last_offline_at DATETIME NULL DEFAULT NULL AFTER status_changed_at,
    ADD COLUMN last_downtime_sec BIGINT UNSIGNED NULL DEFAULT NULL AFTER last_offline_at;

UPDATE rtrwnet_devices
SET status_changed_at = COALESCE(last_seen_at, updated_at, created_at)
WHERE status_changed_at IS NULL AND status IN ('online', 'offline');
