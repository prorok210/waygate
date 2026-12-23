package store

import "github.com/prorok210/waygate/internal/crypto"

const (
	// LegacyMirrorKeyAAD is the pre-v2 table-wide AAD used for subscription_mirrors.key_pem_enc.
	LegacyMirrorKeyAAD = "subscription_mirrors.key_pem"
	// LegacyNodeTLSKeyAAD is the pre-v2 table-wide AAD used for node_tls_certs.key_pem_enc.
	LegacyNodeTLSKeyAAD = nodeTLSKeyAAD
	// LegacyACMEAccountKeyAAD is the pre-v2 table-wide AAD used for acme_accounts.account_key_enc.
	LegacyACMEAccountKeyAAD = "acme_accounts.account_key"
)

// AADAdminTOTPSecret returns the mandatory row-bound AAD for admins.totp_secret_enc.
func AADAdminTOTPSecret(adminID int64) string {
	return crypto.FormatRowAAD("admins", "totp_secret_enc", adminID)
}

// AADAdminRecoveryHashes returns the mandatory row-bound AAD for admins.recovery_hashes_json.
func AADAdminRecoveryHashes(adminID int64) string {
	return crypto.FormatRowAAD("admins", "recovery_hashes_json", adminID)
}

// AADProviderConfig returns the mandatory row-bound AAD for providers.config_enc.
func AADProviderConfig(providerID int64) string {
	return crypto.FormatRowAAD("providers", "config_enc", providerID)
}

// AADNodeConfigTemplate returns the mandatory row-bound AAD for nodes.config_template_enc.
func AADNodeConfigTemplate(nodeID int64) string {
	return crypto.FormatRowAAD("nodes", "config_template_enc", nodeID)
}

// AADNodeRealityPrivateKey returns the mandatory row-bound AAD for nodes.reality_private_key_enc.
func AADNodeRealityPrivateKey(nodeID int64) string {
	return crypto.FormatRowAAD("nodes", "reality_private_key_enc", nodeID)
}

// AADAppSettingSecret returns the mandatory row-bound AAD for app_settings.secret_enc.
func AADAppSettingSecret(key string) string {
	return crypto.FormatAAD("app_settings", "secret_enc", key)
}

// AADExternalGatewayConfig returns the mandatory row-bound AAD for external_gateways.config_enc.
func AADExternalGatewayConfig(gatewayID int64) string {
	return crypto.FormatRowAAD("external_gateways", "config_enc", gatewayID)
}

// AADMirrorKeyPEM returns the mandatory row-bound AAD for subscription_mirrors.key_pem_enc.
func AADMirrorKeyPEM(mirrorID int64) string {
	return crypto.FormatRowAAD("subscription_mirrors", "key_pem_enc", mirrorID)
}

// AADNodeTLSCertKeyPEM returns the mandatory row-bound AAD for node_tls_certs.key_pem_enc.
func AADNodeTLSCertKeyPEM(certID int64) string {
	return crypto.FormatRowAAD("node_tls_certs", "key_pem_enc", certID)
}

// AADACMEAccountKey returns the mandatory row-bound AAD for acme_accounts.account_key_enc.
func AADACMEAccountKey(accountID int64) string {
	return crypto.FormatRowAAD("acme_accounts", "account_key_enc", accountID)
}

// AADEventWebhookSecret returns the mandatory row-bound AAD for event_webhooks.secret_enc.
func AADEventWebhookSecret(webhookID int64) string {
	return crypto.FormatRowAAD("event_webhooks", "secret_enc", webhookID)
}
