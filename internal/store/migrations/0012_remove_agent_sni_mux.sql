-- Remove agent_sni_mux mirror listen mode so waygate-agent remains outside the VPN data plane.
-- Existing agent_sni_mux rows are safely migrated:
--   * core_type = 'none'    -> converted to dedicated_port on :443 (preserving enabled/status)
--   * core_type = 'xray'    -> disabled with clear last_error advising switch to a free dedicated_port
--   * any other core_type   -> disabled with clear last_error advising haproxy_sni or dedicated_port
CREATE TABLE subscription_mirrors_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    node_id INTEGER NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    domain TEXT NOT NULL,
    listen_mode TEXT NOT NULL DEFAULT 'dedicated_port'
        CHECK(listen_mode IN ('dedicated_port', 'haproxy_sni', 'reverse_proxy')),
    listen_port INTEGER NOT NULL DEFAULT 443
        CHECK(listen_port BETWEEN 1 AND 65535),
    tls_mode TEXT NOT NULL DEFAULT 'custom_pem'
        CHECK(tls_mode IN ('custom_pem', 'acme_http01', 'acme_dns01', 'acme_alpn01')),
    cert_pem TEXT NOT NULL DEFAULT '',
    key_pem_enc BLOB,
    cert_not_after TEXT,
    cert_issuer TEXT NOT NULL DEFAULT '',
    cert_fingerprint TEXT NOT NULL DEFAULT '',
    acme_provider TEXT NOT NULL DEFAULT '',
    acme_email TEXT NOT NULL DEFAULT '',
    acme_dns_provider TEXT NOT NULL DEFAULT '',
    acme_dns_creds_enc BLOB,
    acme_last_renew_at TEXT,
    acme_last_error TEXT NOT NULL DEFAULT '',
    dns_provider_id INTEGER NULL REFERENCES providers(id) ON DELETE SET NULL,
    dns_zone_id TEXT NOT NULL DEFAULT '',
    dns_zone_name TEXT NOT NULL DEFAULT '',
    auto_dns INTEGER NOT NULL DEFAULT 0 CHECK(auto_dns IN (0, 1)),
    dns_proxied INTEGER NOT NULL DEFAULT 0 CHECK(dns_proxied IN (0, 1)),
    enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0, 1)),
    status TEXT NOT NULL DEFAULT 'provisioning'
        CHECK(status IN ('provisioning', 'active', 'degraded', 'error', 'disabled')),
    last_check_at TEXT,
    last_latency_ms INTEGER NOT NULL DEFAULT 0,
    consecutive_failures INTEGER NOT NULL DEFAULT 0,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(domain, listen_port)
);

INSERT INTO subscription_mirrors_new (
    id, node_id, domain, listen_mode, listen_port, tls_mode,
    cert_pem, key_pem_enc, cert_not_after, cert_issuer, cert_fingerprint,
    acme_provider, acme_email, acme_dns_provider, acme_dns_creds_enc,
    acme_last_renew_at, acme_last_error,
    dns_provider_id, dns_zone_id, dns_zone_name, auto_dns, dns_proxied,
    enabled, status, last_check_at, last_latency_ms, consecutive_failures, last_error,
    created_at, updated_at
)
SELECT
    m.id,
    m.node_id,
    m.domain,
    CASE
        WHEN m.listen_mode = 'agent_sni_mux' THEN 'dedicated_port'
        ELSE m.listen_mode
    END,
    CASE
        WHEN m.listen_mode = 'agent_sni_mux'
             AND LOWER(TRIM(COALESCE(n.core_type, ''))) = 'none'
             AND (
                 m.listen_port = 443
                 OR NOT EXISTS (
                     SELECT 1
                     FROM subscription_mirrors sm2
                     WHERE sm2.domain = m.domain
                       AND sm2.listen_port = 443
                       AND sm2.id != m.id
                 )
             )
        THEN 443
        ELSE m.listen_port
    END,
    m.tls_mode,
    m.cert_pem,
    m.key_pem_enc,
    m.cert_not_after,
    m.cert_issuer,
    m.cert_fingerprint,
    m.acme_provider,
    m.acme_email,
    m.acme_dns_provider,
    m.acme_dns_creds_enc,
    m.acme_last_renew_at,
    m.acme_last_error,
    m.dns_provider_id,
    m.dns_zone_id,
    m.dns_zone_name,
    m.auto_dns,
    m.dns_proxied,
    CASE
        WHEN m.listen_mode = 'agent_sni_mux'
             AND LOWER(TRIM(COALESCE(n.core_type, ''))) != 'none'
        THEN 0
        ELSE m.enabled
    END,
    CASE
        WHEN m.listen_mode = 'agent_sni_mux'
             AND LOWER(TRIM(COALESCE(n.core_type, ''))) != 'none'
        THEN 'disabled'
        ELSE m.status
    END,
    m.last_check_at,
    m.last_latency_ms,
    m.consecutive_failures,
    CASE
        WHEN m.listen_mode = 'agent_sni_mux'
             AND LOWER(TRIM(COALESCE(n.core_type, ''))) = 'xray'
        THEN 'agent_sni_mux was removed so waygate-agent stays outside the VPN data plane; switch to dedicated_port on a free port (e.g. 8443 or 2096) and re-enable'
        WHEN m.listen_mode = 'agent_sni_mux'
             AND LOWER(TRIM(COALESCE(n.core_type, ''))) = 'haproxy'
        THEN 'agent_sni_mux was removed; switch to haproxy_sni (:443) or dedicated_port on a free port and re-enable'
        WHEN m.listen_mode = 'agent_sni_mux'
             AND LOWER(TRIM(COALESCE(n.core_type, ''))) != 'none'
        THEN 'agent_sni_mux was removed; switch to dedicated_port on a free port and re-enable'
        ELSE m.last_error
    END,
    m.created_at,
    m.updated_at
FROM subscription_mirrors m
LEFT JOIN nodes n ON n.id = m.node_id;

DROP TABLE subscription_mirrors;
ALTER TABLE subscription_mirrors_new RENAME TO subscription_mirrors;

CREATE INDEX IF NOT EXISTS idx_subscription_mirrors_node ON subscription_mirrors(node_id);
CREATE INDEX IF NOT EXISTS idx_subscription_mirrors_status ON subscription_mirrors(status);
CREATE INDEX IF NOT EXISTS idx_subscription_mirrors_dns_provider ON subscription_mirrors(dns_provider_id);
