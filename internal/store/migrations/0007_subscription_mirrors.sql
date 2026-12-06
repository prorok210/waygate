-- Stage 1+ Subscription Mirrors & ACME Accounts schema.
-- Forward-compatible columns for Stage 2 (HTTP-01) and Stage 3 (DNS-01) ACME automation.

CREATE TABLE IF NOT EXISTS subscription_mirrors (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    node_id INTEGER NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    domain TEXT NOT NULL,
    listen_mode TEXT NOT NULL DEFAULT 'dedicated_port'
        CHECK(listen_mode IN ('dedicated_port', 'reverse_proxy')),
    listen_port INTEGER NOT NULL DEFAULT 443
        CHECK(listen_port BETWEEN 1 AND 65535),
    tls_mode TEXT NOT NULL DEFAULT 'custom_pem'
        CHECK(tls_mode IN ('custom_pem', 'acme_http01', 'acme_dns01')),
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

CREATE INDEX IF NOT EXISTS idx_subscription_mirrors_node ON subscription_mirrors(node_id);
CREATE INDEX IF NOT EXISTS idx_subscription_mirrors_status ON subscription_mirrors(status);

CREATE TABLE IF NOT EXISTS acme_accounts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    provider TEXT NOT NULL,
    email TEXT NOT NULL DEFAULT '',
    account_url TEXT NOT NULL DEFAULT '',
    account_key_enc BLOB NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE(provider, email)
);
