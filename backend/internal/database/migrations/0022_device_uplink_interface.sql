-- Store each device's primary uplink interface (e.g. ether1-isp, vlan2345-PMY,
-- sfp-sfpplus2, ge 0/0/1) so NOC throughput reports measure real uplink
-- bandwidth instead of summing/double-counting all ports and devices.

ALTER TABLE rtrwnet_devices
    ADD COLUMN IF NOT EXISTS uplink_interface VARCHAR(128) NOT NULL DEFAULT '' AFTER mikrotik_use_tls;
