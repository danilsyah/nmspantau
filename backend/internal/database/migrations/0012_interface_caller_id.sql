ALTER TABLE network_interface_metrics
    ADD COLUMN caller_id VARCHAR(64) NOT NULL DEFAULT '' AFTER oper_status;
