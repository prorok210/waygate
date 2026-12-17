ALTER TABLE chains
    ADD COLUMN client_inbound_tag TEXT NOT NULL DEFAULT ''
    CHECK (
        client_inbound_tag = '' OR (
            char_length(client_inbound_tag) BETWEEN 1 AND 32
            AND client_inbound_tag ~ '^[a-z0-9](?:[a-z0-9_]|-[a-z0-9_])*$'
            AND client_inbound_tag NOT IN (
                'default', 'primary', 'api', 'client', 'transit', 'direct', 'block', 'blackhole'
            )
            AND client_inbound_tag NOT LIKE 'client-%'
            AND client_inbound_tag NOT LIKE 'transit%'
            AND client_inbound_tag NOT LIKE 'api-%'
            AND client_inbound_tag NOT LIKE 'egress-%'
            AND client_inbound_tag NOT LIKE 'chain-%'
        )
    );

CREATE INDEX idx_chains_client_inbound_tag
    ON chains (client_inbound_tag)
    WHERE client_inbound_tag <> '';
