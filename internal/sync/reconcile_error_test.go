package sync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
	"github.com/prorok210/waygate/internal/topology"
)

func TestSanitizeReconcileText(t *testing.T) {
	t.Parallel()
	pemHeader := "-----BEGIN " + "PRIVATE KEY-----"

	t.Run("preserves concise benign diagnostics and normalizes control chars", func(t *testing.T) {
		got := SanitizeReconcileText("xray service restart failed:\r\n\tbind: address already in use\x00")
		assert.Equal(t, "xray service restart failed: bind: address already in use", got)
	})

	t.Run("truncates overly long text cleanly by rune count", func(t *testing.T) {
		long := strings.Repeat("a", 400)
		got := SanitizeReconcileText(long)
		assert.Len(t, got, maxReconcileReasonRunes)
	})

	secretCases := []struct {
		name         string
		raw          string
		leaks        []string
		wantContains string
	}{
		{name: "pem_block", raw: "tls error: " + pemHeader + "\nsecret-body", leaks: []string{"secret-body", "PRIVATE KEY"}, wantContains: "tls error:"},
		{name: "private_key_phrase", raw: "failed to parse private key material", leaks: []string{"material"}, wantContains: "failed to parse"},
		{name: "privatekey_json", raw: `{"realitySettings":{"privateKey":"super-secret-value"}}`, leaks: []string{"super-secret-value"}},
		{name: "wireguard_secretkey_json", raw: `{"protocol":"wireguard","settings":{"secretKey":"synthetic-wg-secret-key-val"}}`, leaks: []string{"synthetic-wg-secret-key-val"}},
		{name: "socks_pass_json", raw: `{"protocol":"socks","settings":{"servers":[{"users":[{"user":"u","pass":"synthetic-socks-pass-val"}]}]}}`, leaks: []string{"synthetic-socks-pass-val"}},
		{name: "wireguard_uri", raw: "wireguard://synthetic-key@198.51.100.10:51820", leaks: []string{"synthetic-key"}},
		{name: "wg_uri", raw: "wg://synthetic-key@198.51.100.10:51820", leaks: []string{"synthetic-key"}},
		{name: "hysteria2_uri", raw: "hysteria2://hy2-secret-pass@198.51.100.10:443/?sni=example.com", leaks: []string{"hy2-secret-pass"}},
		{name: "tuic_uri", raw: "tuic://uuid-1:tuic-secret-pass@198.51.100.10:443", leaks: []string{"tuic-secret-pass"}},
		{name: "anytls_uri", raw: "anytls://anytls-secret-pass@198.51.100.10:443", leaks: []string{"anytls-secret-pass"}},
		{name: "bearer_token", raw: "auth header rejected: Bearer synthetic-token-12345", leaks: []string{"synthetic-token-12345"}, wantContains: "auth header rejected:"},
		{name: "basic_auth", raw: "upstream rejected Basic dXNlcjpwYXNz", leaks: []string{"dXNlcjpwYXNz"}, wantContains: "upstream rejected"},
		{name: "authorization_header", raw: "Authorization: secret-header-val", leaks: []string{"secret-header-val"}},
		{name: "authorization_header_bearer", raw: "Authorization: Bearer tok", leaks: []string{"tok"}},
		{name: "authorization_header_basic", raw: "Authorization: Basic dXNlcjpwYXNz", leaks: []string{"dXNlcjpwYXNz"}},
		{name: "authorization_header_leading_space", raw: "  authorization: my-secret", leaks: []string{"my-secret"}},
		{name: "authorization_header_newline", raw: "HTTP/1.1 401\r\nAuthorization: my-secret", leaks: []string{"my-secret"}, wantContains: "HTTP/1.1 401"},
		{name: "authorization_header_indented_line", raw: "request failed\n  Authorization: my-secret", leaks: []string{"my-secret"}, wantContains: "request failed"},
		{name: "authorization_header_after_colon", raw: "proto: agent request PUT /agent/v1/xray/config failed: Authorization: raw-secret-token", leaks: []string{"raw-secret-token"}, wantContains: "PUT /agent/v1/xray/config failed:"},
		{name: "authorization_header_after_semicolon", raw: "header rejected; Authorization: secret123", leaks: []string{"secret123"}, wantContains: "header rejected;"},
		{name: "authorization_header_after_comma", raw: "headers, Authorization: secret123", leaks: []string{"secret123"}},
		{name: "authorization_header_in_go_map", raw: "map[Accept:[*/*] Authorization:[secret123]]", leaks: []string{"secret123"}},
		{name: "proxy_authorization_header", raw: "Proxy-Authorization: secret123", leaks: []string{"secret123"}},
		{name: "x_authorization_header", raw: "X-Authorization: secret123", leaks: []string{"secret123"}},
		{name: "word_header_authorization", raw: "http header Authorization: secret123", leaks: []string{"secret123"}},
		{name: "json_authorization_key", raw: `{"Authorization":"secret123"}`, leaks: []string{"secret123"}},
		{name: "urlencoded_authorization_header", raw: "Authorization%3A%20my-secret", leaks: []string{"my-secret"}},
		{name: "acme_phrase_plus_leaked_auth_header", raw: "acme wait dns-01 authorization: Authorization: leaked-secret", leaks: []string{"leaked-secret"}, wantContains: "acme wait dns-01 authorization:"},
		{name: "cookie_header", raw: "Cookie: session=abc123", leaks: []string{"abc123"}},
		{name: "argon2_hash", raw: "$argon2id$v=19$m=65536,t=3,p=4$salt$hash", leaks: []string{"$argon2id$", "salt$hash"}},
		{name: "encrypted_v1_blob", raw: "decrypt v1:YWJjZGVm failed", leaks: []string{"YWJjZGVm"}, wantContains: "decrypt [redacted] failed"},
		{name: "encrypted_v2_blob", raw: "decrypt v2:01234567:YWJjZGVmZ2hp failed", leaks: []string{"YWJjZGVmZ2hp"}, wantContains: "decrypt [redacted] failed"},
		{name: "otpauth_uri", raw: "otpauth://totp/Waygate:admin?secret=JBSWY3DPEHPK3PXP", leaks: []string{"JBSWY3DPEHPK3PXP"}},
		{name: "vless_uri", raw: "vless://11111111-2222-4333-8444-555555555555@198.51.100.10:443", leaks: []string{"11111111-2222-4333-8444-555555555555"}},
		{name: "socks5h_uri_prefix", raw: "socks5h://proxy.example.com:1080", leaks: []string{"socks5h://"}},
		{name: "socks5h_uri_embedded", raw: "dial failed for socks5h://proxy.example.com:1080", leaks: []string{"socks5h://"}, wantContains: "dial failed for"},
		{name: "socks5h_uri_credentials", raw: "socks5h://user:supersecret@proxy.example.com:1080", leaks: []string{"supersecret"}},
		{name: "url_credentials", raw: "dial https://admin:supersecret@proxy.example.com:8443 failed", leaks: []string{"admin", "supersecret"}, wantContains: "proxy.example.com:8443"},
		{name: "url_user_only", raw: "https://user@example.com", leaks: []string{"user@"}},
		{name: "url_empty_user_with_pass", raw: "https://:pass@example.com/path", leaks: []string{":pass@"}},
		{name: "url_at_inside_password", raw: "https://user:p@ss@example.com/path", leaks: []string{"user:p@ss"}},
		{name: "url_ipv6_userinfo", raw: "https://user:pass@[2001:db8::1]:8443/path", leaks: []string{"user:pass"}},
		{name: "url_second_url_has_userinfo", raw: "https://acme-v02.api.letsencrypt.org/directory via https://user:secret@proxy.example.com:8443", leaks: []string{"user:secret"}, wantContains: "acme-v02.api.letsencrypt.org/directory"},
		{name: "url_encoded_userinfo", raw: "https://user%3Apass%40example.com/path", leaks: []string{"user%3Apass"}},
		{name: "url_truncated_userinfo", raw: "dial https://user:secret@", leaks: []string{"user:secret"}, wantContains: "dial"},
		{name: "query_token", raw: "request https://api.example.com/?token=secret123 failed", leaks: []string{"secret123"}, wantContains: "https://api.example.com/"},
		{name: "url_encoded_secret", raw: "error: token%3Dsecret123", leaks: []string{"secret123"}, wantContains: "error:"},
		{name: "raw_xray_clients_json", raw: `{"inbounds":[{"settings":{"clients":[{"id":"11111111-2222-4333-8444-555555555555"}]}}]}`, leaks: []string{"11111111-2222-4333-8444-555555555555"}},
		{name: "goroutine_stack", raw: "panic: goroutine 1 [running]:\n\t/srv/waygate/main.go:42", leaks: []string{"goroutine", "/srv/waygate"}},
	}

	for _, tc := range secretCases {
		t.Run("redacts_"+tc.name, func(t *testing.T) {
			got := SanitizeReconcileText(tc.raw)
			assert.Contains(t, got, "[redacted]")
			for _, leak := range tc.leaks {
				assert.NotContains(t, got, leak)
			}
			if tc.wantContains != "" {
				assert.Contains(t, got, tc.wantContains)
			}
		})
	}

	benignCases := []struct {
		name string
		raw  string
	}{
		{
			name: "acme_wait_dns01_authorization_nxdomain",
			raw:  "acme wait dns-01 authorization: status 400: DNS problem: NXDOMAIN looking up TXT for _acme-challenge.sub.example.com",
		},
		{
			name: "acme_wait_dns01_authorization_error",
			raw:  "acme wait dns-01 authorization: acme: authorization error for sub.example.com: 400 urn:ietf:params:acme:error:dns: DNS problem: NXDOMAIN looking up TXT for _acme-challenge.sub.example.com",
		},
		{
			name: "acme_wait_tls_alpn01_authorization",
			raw:  "acme wait tls-alpn-01 authorization: status 400: Connection refused",
		},
		{
			name: "acme_get_authorization",
			raw:  "acme get authorization: status 403: forbidden",
		},
		{
			name: "acme_get_authorization_token_word",
			raw:  "acme get authorization: token mismatch",
		},
		{
			name: "acme_register_account_url_and_email",
			raw:  "acme register account: status 400: invalid contact mailto:admin@example.com for https://acme-v02.api.letsencrypt.org/acme/new-acct",
		},
		{
			name: "acme_register_account_quoted_url_then_email",
			raw:  `acme register account: Post "https://acme-v02.api.letsencrypt.org/acme/new-acct": account admin@example.com rejected`,
		},
		{
			name: "url_with_email_in_path",
			raw:  "request https://example.com/users/admin@example.com failed",
		},
		{
			name: "url_with_email_in_query",
			raw:  "request https://example.com/lookup?email=admin@example.com failed",
		},
		{
			name: "url_with_at_in_fragment",
			raw:  "request https://example.com/docs#section@2 failed",
		},
	}

	for _, tc := range benignCases {
		t.Run("preserves_"+tc.name, func(t *testing.T) {
			assert.Equal(t, tc.raw, SanitizeReconcileText(tc.raw))
		})
	}
}

func TestClassifyAgentApplyStageAndConciseReason(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		respErr    string
		rolledBack bool
		wantStage  ReconcileStage
		wantReason string
	}{
		{
			name:       "xray_config_test_validate",
			respErr:    "xray config test failed: failed to load config: invalid port",
			rolledBack: false,
			wantStage:  ReconcileStageValidate,
			wantReason: "xray config test failed: failed to load config: invalid port",
		},
		{
			name:       "haproxy_config_check_validate_exit_status",
			respErr:    "haproxy config check failed: exit status 1",
			rolledBack: false,
			wantStage:  ReconcileStageValidate,
			wantReason: "haproxy config check failed: exit status 1",
		},
		{
			name:       "haproxy_config_check_validate_with_bind_keyword",
			respErr:    "haproxy config check failed: [ALERT] bind: invalid port",
			rolledBack: false,
			wantStage:  ReconcileStageValidate,
			wantReason: "haproxy config check failed: [ALERT] bind: invalid port",
		},
		{
			name:       "haproxy_config_test_validate",
			respErr:    "haproxy config test failed: syntax error in frontend",
			rolledBack: false,
			wantStage:  ReconcileStageValidate,
			wantReason: "haproxy config test failed: syntax error in frontend",
		},
		{
			name:       "xray_restart_address_in_use",
			respErr:    "apply failed: xray service restart failed: bind: address already in use",
			rolledBack: true,
			wantStage:  ReconcileStageRestart,
			wantReason: "xray service restart failed: bind: address already in use",
		},
		{
			name:       "xray_not_running_after_restart",
			respErr:    "apply failed: xray process is not running",
			rolledBack: true,
			wantStage:  ReconcileStageRestart,
			wantReason: "xray process is not running",
		},
		{
			name:       "agent_rollback_failed",
			respErr:    "apply failed: xray service restart failed: exit status 1; rollback failed: restore active config: permission denied",
			rolledBack: false,
			wantStage:  ReconcileStageRollback,
			wantReason: "xray service restart failed: exit status 1; rollback failed: restore active config: permission denied",
		},
		{
			name:       "no_restart_refused_apply",
			respErr:    "no_restart apply refused: xray is not running",
			rolledBack: false,
			wantStage:  ReconcileStageApply,
			wantReason: "no_restart apply refused: xray is not running",
		},
		{
			name:       "empty_error_defaults_apply",
			respErr:    "",
			rolledBack: false,
			wantStage:  ReconcileStageApply,
			wantReason: "agent rejected xray config",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantStage, ClassifyAgentApplyStage(tc.respErr, tc.rolledBack))
			assert.Equal(t, tc.wantReason, ConciseAgentApplyReason(tc.respErr, "xray"))
		})
	}
}

func TestReconcileError_RedactsInErrorAndLogValue(t *testing.T) {
	t.Parallel()
	secret := "Bearer top-secret-bearer-token-999"
	recErr := &ReconcileError{
		NodeID:   7,
		NodeName: "exit-eu",
		Stage:    ReconcileStageApply,
		Reason:   secret,
		Err:      fmt.Errorf("%w: %s", ErrConfigApplyFailed, secret),
	}

	require.ErrorIs(t, recErr, ErrConfigApplyFailed)
	assert.NotContains(t, recErr.Error(), "top-secret-bearer-token-999")
	assert.Contains(t, recErr.Error(), "[redacted]")
	assert.Contains(t, recErr.LogError(), "sync: agent rejected xray config:")
	assert.Contains(t, recErr.LogError(), "[redacted]")
	assert.NotContains(t, recErr.LogError(), "top-secret-bearer-token-999")

	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	logger.Error("test", slog.Any("reconcile", recErr))
	logged := buf.String()
	assert.NotContains(t, logged, "top-secret-bearer-token-999")
	assert.Contains(t, logged, "reconcile.node_id=7")
	assert.Contains(t, logged, "reconcile.node_name=exit-eu")
	assert.Contains(t, logged, "reconcile.stage=apply")
	assert.Contains(t, logged, "[redacted]")
}

func TestReconcileCluster_StructuredLoggingAndErrorDiagnostics(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := storetest.Open(t)

	box := testCryptoBox(t)
	priv, pub, sid := testRealityKeyPair(t)
	encPriv, err := box.EncryptString(priv)
	require.NoError(t, err)

	node := &store.Node{
		Name:                 "exit-eu",
		AgentAddr:            "10.250.0.2:9223",
		PublicIPv4:           "198.51.100.20",
		PublicDomain:         "exit.example.com",
		WGIP:                 "10.250.0.2",
		RealitySNI:           "exit.example.com",
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	cases := []struct {
		name           string
		setupAgent     func(t *testing.T) AgentClientFactory
		wantStage      ReconcileStage
		wantReasonPart string
		wantSentinel   error
		forbidSubstr   string
	}{
		{
			name: "agent_restart_bind_address_in_use",
			setupAgent: func(t *testing.T) AgentClientFactory {
				factory := NewMockAgentClientFactory(t)
				client := NewMockAgentClient(t)
				factory.EXPECT().ClientForNode(mock.Anything).Return(client, nil).Once()
				client.EXPECT().ApplyConfig(mock.Anything, mock.Anything).Return(&proto.ApplyConfigResponse{
					Applied:    false,
					RolledBack: true,
					Error:      "apply failed: xray service restart failed: bind: address already in use",
				}, nil).Once()
				return factory
			},
			wantStage:      ReconcileStageRestart,
			wantReasonPart: "xray service restart failed: bind: address already in use",
			wantSentinel:   ErrConfigApplyFailed,
		},
		{
			name: "agent_validate_config_test_failed",
			setupAgent: func(t *testing.T) AgentClientFactory {
				factory := NewMockAgentClientFactory(t)
				client := NewMockAgentClient(t)
				factory.EXPECT().ClientForNode(mock.Anything).Return(client, nil).Once()
				client.EXPECT().ApplyConfig(mock.Anything, mock.Anything).Return(&proto.ApplyConfigResponse{
					Applied:    false,
					RolledBack: false,
					Error:      "xray config test failed: invalid inbound listen port",
				}, nil).Once()
				return factory
			},
			wantStage:      ReconcileStageValidate,
			wantReasonPart: "xray config test failed: invalid inbound listen port",
			wantSentinel:   ErrConfigApplyFailed,
		},
		{
			name: "agent_rollback_failed",
			setupAgent: func(t *testing.T) AgentClientFactory {
				factory := NewMockAgentClientFactory(t)
				client := NewMockAgentClient(t)
				factory.EXPECT().ClientForNode(mock.Anything).Return(client, nil).Once()
				client.EXPECT().ApplyConfig(mock.Anything, mock.Anything).Return(&proto.ApplyConfigResponse{
					Applied:    false,
					RolledBack: false,
					Error:      "apply failed: xray service restart failed: exit status 1; rollback failed: restore active config failed",
				}, nil).Once()
				return factory
			},
			wantStage:      ReconcileStageRollback,
			wantReasonPart: "rollback failed: restore active config failed",
			wantSentinel:   ErrConfigApplyFailed,
		},
		{
			name: "transport_mtls_error_redacts_secrets",
			setupAgent: func(t *testing.T) AgentClientFactory {
				factory := NewMockAgentClientFactory(t)
				client := NewMockAgentClient(t)
				factory.EXPECT().ClientForNode(mock.Anything).Return(client, nil).Once()
				client.EXPECT().ApplyConfig(mock.Anything, mock.Anything).Return(
					nil,
					errors.New("proto: agent request PUT /agent/v1/xray/config failed: Authorization: Bearer secret-mtls-leak-42"),
				).Once()
				return factory
			},
			wantStage:      ReconcileStageApply,
			wantReasonPart: "[redacted]",
			forbidSubstr:   "secret-mtls-leak-42",
		},
		{
			name: "agent_http_400_classified_as_validate",
			setupAgent: func(t *testing.T) AgentClientFactory {
				factory := NewMockAgentClientFactory(t)
				client := NewMockAgentClient(t)
				factory.EXPECT().ClientForNode(mock.Anything).Return(client, nil).Once()
				client.EXPECT().ApplyConfig(mock.Anything, mock.Anything).Return(
					nil,
					&proto.APIError{
						StatusCode: http.StatusBadRequest,
						Code:       "invalid_config",
						Message:    "expected_hash mismatch",
					},
				).Once()
				return factory
			},
			wantStage:      ReconcileStageValidate,
			wantReasonPart: "expected_hash mismatch",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var logBuf bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))
			syncer, err := NewClusterSyncer(SyncerConfig{
				Store:         st,
				Box:           box,
				ClientFactory: tc.setupAgent(t),
				AgentTimeout:  2 * time.Second,
				Logger:        logger,
			})
			require.NoError(t, err)

			err = syncer.ReconcileCluster(ctx)
			require.Error(t, err)
			if tc.wantSentinel != nil {
				require.ErrorIs(t, err, tc.wantSentinel)
			}

			var recErr *ReconcileError
			require.ErrorAs(t, err, &recErr)
			assert.Equal(t, node.ID, recErr.NodeID)
			assert.Equal(t, node.Name, recErr.NodeName)
			assert.Equal(t, tc.wantStage, recErr.Stage)
			assert.Contains(t, recErr.Reason, tc.wantReasonPart)
			assert.True(t, recErr.LoggedBy(logger))

			logged := logBuf.String()
			assert.Contains(t, logged, "level=ERROR")
			assert.Contains(t, logged, fmt.Sprintf("node_id=%d", node.ID))
			assert.Contains(t, logged, "node_name=exit-eu")
			assert.Contains(t, logged, fmt.Sprintf("stage=%s", tc.wantStage))
			assert.Contains(t, logged, "err=")
			if tc.forbidSubstr != "" {
				assert.NotContains(t, logged, tc.forbidSubstr)
				assert.NotContains(t, recErr.Error(), tc.forbidSubstr)
				assert.NotContains(t, recErr.Reason, tc.forbidSubstr)
			}
		})
	}
}

func TestReconcileCluster_PrePushValidationErrorPreservesNodeAndSentinel(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := storetest.Open(t)

	box := testCryptoBox(t)
	priv, pub, sid := testRealityKeyPair(t)
	encPriv, err := box.EncryptString(priv)
	require.NoError(t, err)

	node := &store.Node{
		Name:                 "bad-ext-dest",
		AgentAddr:            "10.250.0.3:9223",
		PublicIPv4:           "198.51.100.30",
		PublicDomain:         "ext.example.com",
		WGIP:                 "10.250.0.3",
		RealityMode:          topology.RealityModeExternal,
		RealitySNI:           "dest.example.com",
		RealityDest:          "dest.example.com:443",
		RealityPrivateKeyEnc: encPriv,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: NewMockAgentClientFactory(t),
		Logger:        logger,
		ResolveIPs: func(_ context.Context, _ string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		},
	})
	require.NoError(t, err)

	err = syncer.ReconcileCluster(ctx)
	require.Error(t, err)
	require.ErrorIs(t, err, topology.ErrInvalidExternalDest)

	var recErr *ReconcileError
	require.ErrorAs(t, err, &recErr)
	assert.Equal(t, node.ID, recErr.NodeID)
	assert.Equal(t, node.Name, recErr.NodeName)
	assert.Equal(t, ReconcileStageValidate, recErr.Stage)
	assert.NotEmpty(t, recErr.Reason)

	logged := logBuf.String()
	assert.Contains(t, logged, "level=ERROR")
	assert.Contains(t, logged, fmt.Sprintf("node_id=%d", node.ID))
	assert.Contains(t, logged, "node_name=bad-ext-dest")
	assert.Contains(t, logged, "stage=validate")
}

func TestReconcileCluster_DBAndDecryptErrorsUseStaticReasonAndLogDetails(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("database read failure uses static reason and logs server-side detail", func(t *testing.T) {
		st := storetest.Open(t)
		require.NoError(t, st.Close())

		var logBuf bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))
		syncer, err := NewClusterSyncer(SyncerConfig{
			Store:         st,
			Box:           testCryptoBox(t),
			ClientFactory: NewMockAgentClientFactory(t),
			Logger:        logger,
		})
		require.NoError(t, err)

		err = syncer.ReconcileCluster(ctx)
		require.Error(t, err)

		var recErr *ReconcileError
		require.ErrorAs(t, err, &recErr)
		assert.Equal(t, ReconcileStageValidate, recErr.Stage)
		assert.Equal(t, "failed to load cluster state", recErr.Reason)
		assert.NotContains(t, recErr.Reason, "database")
		assert.NotContains(t, recErr.Reason, "closed")

		logged := logBuf.String()
		assert.Contains(t, logged, "level=ERROR")
		assert.Contains(t, logged, "stage=validate")
		assert.Contains(t, logged, "sync: load cluster snapshot:")
		assert.Contains(t, logged, "closed pool")
	})

	t.Run("gateway decrypt failure uses static reason and logs server-side detail", func(t *testing.T) {
		st := storetest.Open(t)

		box := testCryptoBox(t)
		otherBox := testCryptoBox(t)
		priv, pub, sid := testRealityKeyPair(t)
		encPriv, err := box.EncryptString(priv)
		require.NoError(t, err)

		node := &store.Node{
			Name:                 "gw-node",
			AgentAddr:            "10.250.0.4:9223",
			PublicIPv4:           "198.51.100.40",
			PublicDomain:         "gw-node.example.com",
			WGIP:                 "10.250.0.4",
			CoverTLSPort:         9443,
			RealitySNI:           "gw-node.example.com",
			RealityPrivateKeyEnc: encPriv,
			RealityPublicKey:     pub,
			RealityShortID:       sid,
			Enabled:              true,
		}
		require.NoError(t, st.CreateNode(ctx, node))

		badEncGW, err := otherBox.EncryptString(`{"protocol":"vless","host":"203.0.113.9","port":443}`)
		require.NoError(t, err)
		gw := &store.ExternalGateway{
			Name:        "bad-key-gw",
			Protocol:    "vless",
			ConfigEnc:   badEncGW,
			SummaryJSON: `{"protocol":"vless","host":"203.0.113.9","port":443}`,
		}
		require.NoError(t, st.CreateExternalGateway(ctx, gw))

		chain := &store.Chain{
			Name:       "gw-chain",
			EntryPort:  443,
			EgressMode: topology.ChainModeGateway,
			GatewayID:  &gw.ID,
			Enabled:    true,
			Hops: []store.ChainHop{
				{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node.ID},
			},
		}
		require.NoError(t, st.CreateChain(ctx, chain))

		var logBuf bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))
		syncer, err := NewClusterSyncer(SyncerConfig{
			Store:         st,
			Box:           box,
			ClientFactory: NewMockAgentClientFactory(t),
			Logger:        logger,
		})
		require.NoError(t, err)

		err = syncer.ReconcileCluster(ctx)
		require.Error(t, err)

		var recErr *ReconcileError
		require.ErrorAs(t, err, &recErr)
		assert.Equal(t, ReconcileStageValidate, recErr.Stage)
		assert.Equal(t, "gateway config decryption failed", recErr.Reason)

		logged := logBuf.String()
		assert.Contains(t, logged, "level=ERROR")
		assert.Contains(t, logged, "stage=validate")
		assert.Contains(t, logged, "decrypt gateway")
	})
}
