ALTER TABLE nodes
    ADD COLUMN traffic_stats_mode TEXT NOT NULL DEFAULT ''
    CHECK (traffic_stats_mode IN ('', 'v2ray_api', 'clash_api', 'unavailable'));
