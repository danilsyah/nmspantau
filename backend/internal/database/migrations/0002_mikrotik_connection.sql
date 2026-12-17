ALTER TABLE rtrwnet_devices
    ADD COLUMN connection_type ENUM('snmp', 'api', 'http') NOT NULL DEFAULT 'snmp' AFTER device_type,
    ADD COLUMN mikrotik_username VARCHAR(190) NOT NULL DEFAULT '' AFTER snmp_port,
    ADD COLUMN mikrotik_password VARCHAR(255) NOT NULL DEFAULT '' AFTER mikrotik_username,
    ADD COLUMN mikrotik_port SMALLINT UNSIGNED NOT NULL DEFAULT 0 AFTER mikrotik_password,
    ADD COLUMN mikrotik_use_tls TINYINT(1) NOT NULL DEFAULT 0 AFTER mikrotik_port;
