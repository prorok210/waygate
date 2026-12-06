-- Stage 3 Managed Subscription Mirrors: shared :443 via agent_sni_mux and haproxy_sni.
CREATE TABLE subscription_mirrors_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    node_id INTEGER NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    domain TEXT NOT NULL,
    listen_mode TEXT NOT NULL DEFAULT 'dedicated_port'
        CHECK(listen_mode IN ('dedicated_port', 'agent_sni_mux', 'haproxy_sni', 'reverse_proxy')),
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
    dns_provider_id, auto_dns, dns_proxied,
    enabled, status, last_check_at, last_latency_ms, consecutive_failures, last_error,
    created_at, updated_at
)
SELECT
    id, node_id, domain, listen_mode, listen_port, tls_mode,
    cert_pem, key_pem_enc, cert_not_after, cert_issuer, cert_fingerprint,
    acme_provider, acme_email, acme_dns_provider, acme_dns_creds_enc,
    acme_last_renew_at, acme_last_error,
    dns_provider_id, auto_dns, dns_proxied,
    enabled, status, last_check_at, last_latency_ms, consecutive_failures, last_error,
    created_at, updated_at
FROM subscription_mirrors;

DROP TABLE subscription_mirrors;
ALTER TABLE subscription_mirrors_new RENAME TO subscription_mirrors;

CREATE INDEX IF NOT EXISTS idx_subscription_mirrors_node ON subscription_mirrors(node_id);
CREATE INDEX IF NOT EXISTS idx_subscription_mirrors_status ON subscription_mirrors(status);
CREATE INDEX IF NOT EXISTS idx_subscription_mirrors_dns_provider ON subscription_mirrors(dns_provider_id);
