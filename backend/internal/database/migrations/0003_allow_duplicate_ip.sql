ALTER TABLE rtrwnet_devices
    DROP INDEX uq_rtrwnet_devices_ip,
    ADD KEY idx_rtrwnet_devices_ip (ip_address);
