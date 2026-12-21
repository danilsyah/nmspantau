-- Allow storing multiple comma-separated uplink interfaces per device
-- (e.g. "vlan2345-PMY,ether3") for multi-homed ISP / dual-uplink routers.

ALTER TABLE rtrwnet_devices
    MODIFY COLUMN uplink_interface VARCHAR(512) NOT NULL DEFAULT '';
