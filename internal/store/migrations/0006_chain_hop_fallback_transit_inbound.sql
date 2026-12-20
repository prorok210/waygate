ALTER TABLE chain_hops
    ADD COLUMN fallback_transit_inbound_tag TEXT NOT NULL DEFAULT ''
    CHECK (
        fallback_transit_inbound_tag = '' OR (
            char_length(fallback_transit_inbound_tag) BETWEEN 1 AND 32
            AND fallback_transit_inbound_tag ~ '^[a-z0-9](?:[a-z0-9_]|-[a-z0-9_])*$'
            AND fallback_transit_inbound_tag NOT IN (
                'default', 'primary', 'api', 'client', 'transit', 'direct', 'block', 'blackhole',
                'v4', 'v6', 'wg', 'wg-tcp'
            )
            AND fallback_transit_inbound_tag NOT LIKE 'client-%'
            AND fallback_transit_inbound_tag NOT LIKE 'transit%'
            AND fallback_transit_inbound_tag NOT LIKE 'api-%'
            AND fallback_transit_inbound_tag NOT LIKE 'egress-%'
            AND fallback_transit_inbound_tag NOT LIKE 'chain-%'
            AND fallback_transit_inbound_tag NOT LIKE '%-v4'
            AND fallback_transit_inbound_tag NOT LIKE '%-v6'
            AND fallback_transit_inbound_tag NOT LIKE '%-wg'
            AND fallback_transit_inbound_tag NOT LIKE '%-wg-tcp'
        )
    );

ALTER TABLE chain_hops
    ADD CONSTRAINT chk_chain_hops_distinct_transit_inbounds
    CHECK (
        fallback_transit_inbound_tag = ''
        OR fallback_transit_inbound_tag <> transit_inbound_tag
    );

CREATE INDEX idx_chain_hops_fallback_transit_inbound_tag
    ON chain_hops (node_id, fallback_transit_inbound_tag)
    WHERE fallback_transit_inbound_tag <> '';
