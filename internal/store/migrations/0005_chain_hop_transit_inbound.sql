ALTER TABLE chain_hops
    ADD COLUMN transit_inbound_tag TEXT NOT NULL DEFAULT ''
    CHECK (
        transit_inbound_tag = '' OR (
            char_length(transit_inbound_tag) BETWEEN 1 AND 32
            AND transit_inbound_tag ~ '^[a-z0-9](?:[a-z0-9_]|-[a-z0-9_])*$'
            AND transit_inbound_tag NOT IN (
                'default', 'primary', 'api', 'client', 'transit', 'direct', 'block', 'blackhole',
                'v4', 'v6', 'wg', 'wg-tcp'
            )
            AND transit_inbound_tag NOT LIKE 'client-%'
            AND transit_inbound_tag NOT LIKE 'transit%'
            AND transit_inbound_tag NOT LIKE 'api-%'
            AND transit_inbound_tag NOT LIKE 'egress-%'
            AND transit_inbound_tag NOT LIKE 'chain-%'
            AND transit_inbound_tag NOT LIKE '%-v4'
            AND transit_inbound_tag NOT LIKE '%-v6'
            AND transit_inbound_tag NOT LIKE '%-wg'
            AND transit_inbound_tag NOT LIKE '%-wg-tcp'
        )
    );

CREATE INDEX idx_chain_hops_transit_inbound_tag
    ON chain_hops (node_id, transit_inbound_tag)
    WHERE transit_inbound_tag <> '';
