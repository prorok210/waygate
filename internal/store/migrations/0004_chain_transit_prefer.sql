CREATE TABLE chain_hops_new (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	chain_id INTEGER NOT NULL REFERENCES chains(id) ON DELETE CASCADE,
	hop_order INTEGER NOT NULL CHECK (hop_order >= 0 AND hop_order <= 15),
	kind TEXT NOT NULL DEFAULT 'node' CHECK (kind IN ('node', 'gateway')),
	node_id INTEGER NULL REFERENCES nodes(id) ON DELETE RESTRICT,
	gateway_id INTEGER NULL REFERENCES external_gateways(id) ON DELETE RESTRICT,
	transit_family TEXT NOT NULL DEFAULT 'ipv4' CHECK (transit_family IN ('ipv4', 'ipv6', 'ipv6_prefer', 'ipv4_prefer', 'wg0', 'auto')),
	transit_uuid TEXT NOT NULL DEFAULT '',
	CHECK (hop_order > 0 OR kind = 'node'),
	CHECK (
		(kind = 'node' AND node_id IS NOT NULL AND gateway_id IS NULL AND transit_family IN ('ipv4', 'ipv6', 'ipv6_prefer', 'ipv4_prefer', 'wg0')) OR
		(kind = 'gateway' AND gateway_id IS NOT NULL AND node_id IS NULL AND transit_family = 'auto')
	),
	UNIQUE(chain_id, hop_order)
);

INSERT INTO chain_hops_new (id, chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid)
SELECT id, chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid FROM chain_hops;

DROP TABLE chain_hops;
ALTER TABLE chain_hops_new RENAME TO chain_hops;

CREATE UNIQUE INDEX idx_chain_hops_chain_node ON chain_hops(chain_id, node_id) WHERE node_id IS NOT NULL;
CREATE UNIQUE INDEX idx_chain_hops_chain_gateway ON chain_hops(chain_id, gateway_id) WHERE gateway_id IS NOT NULL;
CREATE INDEX idx_chain_hops_node_id ON chain_hops(node_id);
CREATE INDEX idx_chain_hops_gateway_id ON chain_hops(gateway_id);
