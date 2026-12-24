ALTER TABLE olt_onus
    ADD COLUMN archived_at DATETIME NULL DEFAULT NULL AFTER last_polled_at,
    ADD COLUMN archive_reason VARCHAR(32) NOT NULL DEFAULT '' AFTER archived_at,
    ADD INDEX idx_olt_onus_device_archive_status (device_id, archived_at, status);

ALTER TABLE app_settings
    ADD COLUMN onu_auto_archive_days INT NOT NULL DEFAULT 7 AFTER subscriber_drop_min_sessions;

-- Auto-archive ONUs that have already been continuously offline for >= 7 days.
UPDATE olt_onus
SET archived_at = UTC_TIMESTAMP(),
    archive_reason = 'auto'
WHERE archived_at IS NULL
  AND status = 'offline'
  AND COALESCE(status_changed_at, last_offline_at, created_at) <= UTC_TIMESTAMP() - INTERVAL 7 DAY;
