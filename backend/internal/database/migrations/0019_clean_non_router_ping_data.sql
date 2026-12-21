-- Clean historical internet ping checks & daily ping rollups captured from
-- non-router devices (e.g., distribution switches without DNS resolvers) so
-- global internet quality metrics reflect Router gateways only.

DELETE p FROM ping_checks p
INNER JOIN rtrwnet_devices d ON d.id = p.device_id
WHERE d.device_type <> 'router';

DELETE r FROM daily_ping_rollups r
INNER JOIN rtrwnet_devices d ON d.id = r.device_id
WHERE d.device_type <> 'router';
