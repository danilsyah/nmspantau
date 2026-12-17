ALTER TABLE network_interface_metrics
    ADD COLUMN oper_status VARCHAR(16) NULL AFTER tx_bps;

ALTER TABLE alerts_log
    ADD COLUMN subject_type VARCHAR(24) NOT NULL DEFAULT '' AFTER metric_type,
    ADD COLUMN subject_key VARCHAR(128) NOT NULL DEFAULT '' AFTER subject_type,
    ADD COLUMN subject_name VARCHAR(190) NOT NULL DEFAULT '' AFTER subject_key,
    ADD COLUMN status ENUM('online', 'offline') NULL AFTER subject_name,
    ADD COLUMN message TEXT NULL AFTER status,
    ADD COLUMN sent_at DATETIME NULL AFTER sent_to_wa,
    ADD COLUMN error_message TEXT NULL AFTER sent_at,
    ADD KEY idx_alerts_log_subject (subject_type, subject_key, created_at);
