package store

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/crypto"
)

func TestRotateEncryptionKeyAcrossAllTablesAndAADBinding(t *testing.T) {
	t.Parallel()
	st := openTestStore(t)
	ctx := context.Background()

	oldKey, err := crypto.GenerateKey()
	require.NoError(t, err)
	newKey, err := crypto.GenerateKey()
	require.NoError(t, err)
	oldBox, err := crypto.NewBox(oldKey)
	require.NoError(t, err)
	newBox, err := crypto.NewBox(newKey)
	require.NoError(t, err)
	require.NotEqual(t, oldBox.KeyID(), newBox.KeyID())

	// 1. Seed admins (legacy v1 TOTP secret + legacy v1 recovery hashes).
	totpEnc, err := oldBox.EncryptString("JBSWY3DPEHPK3PXP")
	require.NoError(t, err)
	recEnc, err := oldBox.EncryptString(`["hash-a","hash-b"]`)
	require.NoError(t, err)
	admin := &Admin{
		Username:           "rotadmin",
		PasswordHash:       "$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA",
		TOTPSecretEnc:      totpEnc,
		TOTPEnabled:        true,
		RecoveryHashesJSON: recEnc,
	}
	require.NoError(t, st.CreateAdmin(ctx, admin))

	// 2. Seed providers (legacy v1).
	provEnc, err := oldBox.EncryptString(`{"api_token":"cf-token-123"}`)
	require.NoError(t, err)
	prov := &Provider{Name: "cf-rot", Kind: "cloudflare", Category: "dns", ConfigEnc: provEnc}
	require.NoError(t, st.CreateProvider(ctx, prov))

	// 3. Seed node (v2 oldBox reality key + legacy v1 config template).
	tmplEnc, err := oldBox.EncryptString(`{"inbounds":[]}`)
	require.NoError(t, err)
	node := &Node{
		Name:              "node-rot",
		ConnectionMode:    NodeConnectionModeReverse,
		AgentID:           "agent-rot-1",
		PublicIPv4:        "198.51.100.11",
		ConfigTemplateEnc: tmplEnc,
		Enabled:           true,
	}
	require.NoError(t, st.CreateNodeWithSeal(ctx, node, func(nodeID int64) (string, error) {
		return oldBox.EncryptStringV2("priv-key-material-1", AADNodeRealityPrivateKey(nodeID))
	}))

	// 4. Seed app_settings (legacy v1).
	tgEnc, err := oldBox.EncryptString("123456:ABC-bot-token")
	require.NoError(t, err)
	require.NoError(t, st.UpsertAppSetting(ctx, &AppSetting{
		Key:       "telegram",
		ValueJSON: `{"enabled":true}`,
		SecretEnc: tgEnc,
	}))

	// 5. Seed external_gateways (v2 oldBox via CreateExternalGatewayWithSeal).
	gw := &ExternalGateway{
		Name:        "gw-rot",
		Protocol:    "socks",
		SummaryJSON: `{"host":"203.0.113.5","port":1080}`,
	}
	require.NoError(t, st.CreateExternalGatewayWithSeal(ctx, gw, func(gwID int64) (string, error) {
		return oldBox.EncryptStringV2(`{"protocol":"socks","host":"203.0.113.5","port":1080}`, AADExternalGatewayConfig(gwID))
	}))

	// 6. Seed subscription_mirrors (legacy raw BYTEA).
	legacyMirrorKey, err := oldBox.EncryptWithAAD([]byte("MIRROR-KEY-PEM\n"), []byte(LegacyMirrorKeyAAD))
	require.NoError(t, err)
	mirror, err := st.CreateMirror(ctx, &SubscriptionMirror{
		NodeID:     node.ID,
		Domain:     "mirror.example.com",
		ListenMode: MirrorListenModeDedicatedPort,
		ListenPort: 8445,
		TLSMode:    MirrorTLSModeCustomPEM,
		CertPEM:    "CERT-PEM",
		KeyPEMEnc:  legacyMirrorKey,
		Enabled:    true,
		Status:     MirrorStatusActive,
	})
	require.NoError(t, err)

	// 7. Seed node_tls_certs (legacy raw BYTEA).
	legacyCertKey, err := EncryptNodeTLSKey(oldBox, []byte("NODE-TLS-KEY-PEM\n"))
	require.NoError(t, err)
	cert, err := st.CreateNodeTLSCert(ctx, &NodeTLSCert{
		NodeID:        node.ID,
		Domain:        "edge.example.com",
		ChallengeType: NodeTLSChallengeDNS01,
		Status:        NodeTLSCertStatusValid,
		CertPEM:       "NODE-CERT-PEM",
		KeyPEMEnc:     legacyCertKey,
	})
	require.NoError(t, err)

	// 8. Seed acme_accounts (legacy raw BYTEA).
	legacyACMEKey, err := oldBox.EncryptWithAAD([]byte("ACME-DER-BYTES"), []byte(LegacyACMEAccountKeyAAD))
	require.NoError(t, err)
	acct, err := st.UpsertACMEAccount(ctx, &ACMEAccount{
		Provider:      "letsencrypt",
		Email:         "ops@example.com",
		AccountURL:    "https://acme.example.com/acct/1",
		AccountKeyEnc: legacyACMEKey,
	})
	require.NoError(t, err)

	// 9. Seed event_webhooks (v2 oldBox via CreateEventWebhookWithSeal).
	wh := &EventWebhook{
		Name:           "wh-rot",
		URL:            "https://hooks.example.com/rot",
		Events:         []string{"node.offline"},
		Enabled:        true,
		TimeoutSeconds: 10,
	}
	require.NoError(t, st.CreateEventWebhookWithSeal(ctx, wh, func(whID int64) (string, error) {
		return oldBox.EncryptStringV2("whsec-rot-secret", AADEventWebhookSecret(whID))
	}))

	// Dry-run verifies everything without modifying DB rows.
	dryReport, err := st.RotateEncryptionKey(ctx, oldBox, newBox, RotateKeyOptions{DryRun: true})
	require.NoError(t, err)
	assert.True(t, dryReport.DryRun)
	assert.Equal(t, 11, dryReport.TotalScanned)
	assert.Equal(t, 11, dryReport.TotalRotated)

	gotProvBefore, err := st.GetProviderByID(ctx, prov.ID)
	require.NoError(t, err)
	assert.Equal(t, provEnc, gotProvBefore.ConfigEnc, "dry-run must not modify stored ciphertext")

	// Execute real rotation.
	report, err := st.RotateEncryptionKey(ctx, oldBox, newBox, RotateKeyOptions{DryRun: false})
	require.NoError(t, err)
	assert.False(t, report.DryRun)
	assert.Equal(t, oldBox.KeyID(), report.OldKeyID)
	assert.Equal(t, newBox.KeyID(), report.NewKeyID)
	assert.Equal(t, 11, report.TotalScanned)
	assert.Equal(t, 11, report.TotalRotated)

	// Verify all 11 columns now carry v2:<newKeyID> / WGV2:<newKeyID> envelopes and resist cross-row transplantation.
	gotAdmin, err := st.GetAdminByID(ctx, admin.ID)
	require.NoError(t, err)
	kid, ok := crypto.ParseV2KeyID(gotAdmin.TOTPSecretEnc)
	require.True(t, ok)
	assert.Equal(t, newBox.KeyID(), kid)
	plainTOTP, err := newBox.DecryptStringV2(gotAdmin.TOTPSecretEnc, AADAdminTOTPSecret(admin.ID))
	require.NoError(t, err)
	assert.Equal(t, "JBSWY3DPEHPK3PXP", plainTOTP)
	_, err = newBox.DecryptStringV2(gotAdmin.TOTPSecretEnc, AADAdminTOTPSecret(admin.ID+1))
	require.Error(t, err, "cross-row AAD transplantation must fail")

	plainRec, err := newBox.DecryptStringV2(gotAdmin.RecoveryHashesJSON, AADAdminRecoveryHashes(admin.ID))
	require.NoError(t, err)
	assert.Equal(t, `["hash-a","hash-b"]`, plainRec)

	gotProv, err := st.GetProviderByID(ctx, prov.ID)
	require.NoError(t, err)
	plainProv, err := newBox.DecryptStringV2(gotProv.ConfigEnc, AADProviderConfig(prov.ID))
	require.NoError(t, err)
	assert.JSONEq(t, `{"api_token":"cf-token-123"}`, plainProv)

	gotNode, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	plainPriv, err := newBox.DecryptStringV2(gotNode.RealityPrivateKeyEnc, AADNodeRealityPrivateKey(node.ID))
	require.NoError(t, err)
	assert.Equal(t, "priv-key-material-1", plainPriv)
	plainTmpl, err := newBox.DecryptStringV2(gotNode.ConfigTemplateEnc, AADNodeConfigTemplate(node.ID))
	require.NoError(t, err)
	assert.JSONEq(t, `{"inbounds":[]}`, plainTmpl)

	gotSetting, err := st.GetAppSetting(ctx, "telegram")
	require.NoError(t, err)
	plainTG, err := newBox.DecryptStringV2(gotSetting.SecretEnc, AADAppSettingSecret("telegram"))
	require.NoError(t, err)
	assert.Equal(t, "123456:ABC-bot-token", plainTG)

	gotGW, err := st.GetExternalGatewayByID(ctx, gw.ID)
	require.NoError(t, err)
	plainGW, err := newBox.DecryptStringV2(gotGW.ConfigEnc, AADExternalGatewayConfig(gw.ID))
	require.NoError(t, err)
	assert.JSONEq(t, `{"protocol":"socks","host":"203.0.113.5","port":1080}`, plainGW)

	gotMirror, err := st.GetMirror(ctx, mirror.ID)
	require.NoError(t, err)
	bkid, ok := crypto.ParseBytesV2KeyID(gotMirror.KeyPEMEnc)
	require.True(t, ok)
	assert.Equal(t, newBox.KeyID(), bkid)
	plainMirrorKey, err := newBox.DecryptBytesV2(gotMirror.KeyPEMEnc, AADMirrorKeyPEM(mirror.ID), "")
	require.NoError(t, err)
	assert.Equal(t, []byte("MIRROR-KEY-PEM\n"), plainMirrorKey)
	_, err = newBox.DecryptBytesV2(gotMirror.KeyPEMEnc, AADMirrorKeyPEM(mirror.ID+1), "")
	require.Error(t, err, "cross-row mirror key transplantation must fail")

	gotCert, err := st.GetNodeTLSCert(ctx, cert.ID)
	require.NoError(t, err)
	plainCertKey, err := DecryptNodeTLSKeyForRow(newBox, cert.ID, gotCert.KeyPEMEnc)
	require.NoError(t, err)
	assert.Equal(t, []byte("NODE-TLS-KEY-PEM\n"), plainCertKey)

	gotAcct, err := st.GetACMEAccount(ctx, "letsencrypt", "ops@example.com")
	require.NoError(t, err)
	plainACMEKey, err := newBox.DecryptBytesV2(gotAcct.AccountKeyEnc, AADACMEAccountKey(acct.ID), "")
	require.NoError(t, err)
	assert.Equal(t, []byte("ACME-DER-BYTES"), plainACMEKey)

	gotWH, err := st.GetEventWebhookByID(ctx, wh.ID)
	require.NoError(t, err)
	plainWH, err := newBox.DecryptStringV2(gotWH.SecretEnc, AADEventWebhookSecret(wh.ID))
	require.NoError(t, err)
	assert.Equal(t, "whsec-rot-secret", plainWH)
	_, err = newBox.DecryptStringV2(gotWH.SecretEnc, AADEventWebhookSecret(wh.ID+1))
	require.Error(t, err, "cross-row webhook secret transplantation must fail")

	// Re-running rotation against newBox is idempotent.
	secondReport, err := st.RotateEncryptionKey(ctx, newBox, newBox, RotateKeyOptions{DryRun: false})
	require.NoError(t, err)
	assert.Equal(t, 11, secondReport.TotalScanned)
	assert.Equal(t, 0, secondReport.TotalRotated)
}

func TestAtomicInsertWithSealRollback(t *testing.T) {
	t.Parallel()
	st := openTestStore(t)
	ctx := context.Background()
	boom := errors.New("seal failed")

	node := &Node{Name: "rollback-node", ConnectionMode: NodeConnectionModeReverse, AgentID: "agent-rb"}
	err := st.CreateNodeWithSeal(ctx, node, func(int64) (string, error) { return "", boom })
	require.ErrorIs(t, err, boom)
	_, err = st.GetNodeByName(ctx, "rollback-node")
	require.ErrorIs(t, err, ErrNotFound)

	prov := &Provider{Name: "rollback-prov", Kind: "cloudflare", Category: "dns"}
	err = st.CreateProviderWithSeal(ctx, prov, func(int64) (string, error) { return "", boom })
	require.ErrorIs(t, err, boom)
	list, err := st.ListProviders(ctx)
	require.NoError(t, err)
	assert.Empty(t, list)

	gw := &ExternalGateway{Name: "rollback-gw", Protocol: "socks"}
	err = st.CreateExternalGatewayWithSeal(ctx, gw, func(int64) (string, error) { return "", boom })
	require.ErrorIs(t, err, boom)
	_, err = st.GetExternalGatewayByName(ctx, "rollback-gw")
	require.ErrorIs(t, err, ErrNotFound)

	_, err = st.UpsertACMEAccountWithSeal(ctx, &ACMEAccount{
		Provider:   "letsencrypt",
		Email:      "rb@example.com",
		AccountURL: "https://acme.example.com/rb",
	}, func(int64) ([]byte, error) { return nil, boom })
	require.ErrorIs(t, err, boom)
	_, err = st.GetACMEAccount(ctx, "letsencrypt", "rb@example.com")
	require.ErrorIs(t, err, ErrNotFound)

	wh := &EventWebhook{Name: "rollback-wh", URL: "https://hooks.example.com/rb", Events: []string{"node.offline"}, Enabled: true}
	err = st.CreateEventWebhookWithSeal(ctx, wh, func(int64) (string, error) { return "", boom })
	require.ErrorIs(t, err, boom)
	whList, err := st.ListEventWebhooks(ctx)
	require.NoError(t, err)
	assert.Empty(t, whList)
}
