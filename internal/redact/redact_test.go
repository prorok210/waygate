package redact

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSecretNeverLeaksAcrossSerializers(t *testing.T) {
	t.Parallel()

	raw := "super-secret-value-999"
	sec := Secret(raw)

	assert.Equal(t, Placeholder, sec.String())
	assert.Equal(t, Placeholder, sec.GoString())
	assert.Equal(t, Placeholder, fmt.Sprint(sec))
	assert.Equal(t, Placeholder, fmt.Sprintf("%#v", sec))
	assert.Equal(t, raw, sec.Unwrap())
	assert.False(t, sec.IsEmpty())
	assert.True(t, Secret("").IsEmpty())

	jsonBytes, err := json.Marshal(struct {
		Token Secret `json:"token"`
	}{Token: sec})
	require.NoError(t, err)
	assert.NotContains(t, string(jsonBytes), raw)
	assert.Contains(t, string(jsonBytes), Placeholder)

	textBytes, err := sec.MarshalText()
	require.NoError(t, err)
	assert.Equal(t, Placeholder, string(textBytes))

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	logger.Info("check", slog.Any("secret", sec))
	assert.NotContains(t, logBuf.String(), raw)
	assert.Contains(t, logBuf.String(), Placeholder)
}

func TestShouldRedactKeyValuePreservesSafeFlagsAndCounters(t *testing.T) {
	t.Parallel()

	// Safe booleans and metadata counters MUST be preserved.
	assert.False(t, ShouldRedactKeyValue("bot_token_configured", true))
	assert.False(t, ShouldRedactKeyValue("totp_enabled", false))
	assert.False(t, ShouldRedactKeyValue("recovery_codes_issued", 8))
	assert.False(t, ShouldRedactKeyValue("token_ttl_minutes", 15))
	assert.False(t, ShouldRedactKeyValue("sub_prefix_configured", true))
	assert.False(t, ShouldRedactKeyValue("has_api_token", true))
	assert.False(t, ShouldRedactKeyValue("recovery_count", int64(5)))

	// Real secret values MUST still be redacted.
	assert.True(t, ShouldRedactKeyValue("bot_token", "123456:ABC-DEF"))
	assert.True(t, ShouldRedactKeyValue("password", "correct-horse-battery"))
	assert.True(t, ShouldRedactKeyValue("totp_code", 123456))
	assert.True(t, ShouldRedactKeyValue("otp", 654321))
	assert.True(t, ShouldRedactKeyValue("recovery_code", "ABCD-EFGH"))
	assert.True(t, ShouldRedactKeyValue("api_key", "cf-token-xyz"))
	assert.True(t, ShouldRedactKeyValue("config_enc", "v2:a1b2c3d4:ciphertext"))
}

func TestMaskDiagnosticSurgicalPreservesContextAndMasksAllSchemes(t *testing.T) {
	t.Parallel()

	pemHeader := "-----BEGIN " + "PRIVATE KEY-----"
	pemFooter := "-----END " + "PRIVATE KEY-----"

	cases := []struct {
		name         string
		input        string
		wantContains []string
		wantAbsent   []string
	}{
		{
			name:         "preserves_http_status_and_masks_auth_header",
			input:        "HTTP/1.1 401\r\nAuthorization: my-secret-token",
			wantContains: []string{"HTTP/1.1 401", "Authorization: [redacted]"},
			wantAbsent:   []string{"my-secret-token"},
		},
		{
			name:         "preserves_grpc_stage_and_masks_bearer",
			input:        "rpc error: code = Unavailable desc = Bearer grpc-secret-token-999",
			wantContains: []string{"rpc error: code = Unavailable desc =", "Bearer [redacted]"},
			wantAbsent:   []string{"grpc-secret-token-999"},
		},
		{
			name:         "preserves_endpoint_and_masks_auth_header",
			input:        "proto: agent request PUT /agent/v1/xray/config failed: Authorization: raw-secret-token",
			wantContains: []string{"proto: agent request PUT /agent/v1/xray/config failed:", "Authorization: [redacted]"},
			wantAbsent:   []string{"raw-secret-token"},
		},
		{
			name:         "preserves_host_and_masks_url_userinfo",
			input:        "dial https://admin:supersecret@proxy.example.com:8443/api failed",
			wantContains: []string{"dial https://[redacted]@proxy.example.com:8443/api failed"},
			wantAbsent:   []string{"admin", "supersecret"},
		},
		{
			name:         "preserves_prefix_and_masks_pem_block",
			input:        "tls error: " + pemHeader + "\nMIIEvQIBADANBgkqh\n" + pemFooter + " while loading cert",
			wantContains: []string{"tls error:", "[redacted]", "while loading cert"},
			wantAbsent:   []string{"MIIEvQIBADANBgkqh", "PRIVATE KEY"},
		},
		{
			name:         "masks_hysteria2_uri",
			input:        "probe failed for hysteria2://pass123@198.51.100.10:443/?sni=example.com timeout",
			wantContains: []string{"probe failed for [redacted] timeout"},
			wantAbsent:   []string{"pass123", "hysteria2://"},
		},
		{
			name:         "masks_hy2_tuic_anytls_wireguard_vless_vmess_trojan_ss",
			input:        "uris: hy2://p@h:443 tuic://u:p@h:443 anytls://p@h:443 wireguard://k@h:51820 vless://id@h:443 vmess://abc trojan://p@h:443 ss://abc@h:8388 done",
			wantContains: []string{"uris:", "[redacted]", "done"},
			wantAbsent:   []string{"hy2://", "tuic://", "anytls://", "wireguard://", "vless://", "vmess://", "trojan://", "ss://"},
		},
		{
			name:         "masks_telegram_bot_token_and_join_token",
			input:        "POST https://api.telegram.org/bot123456:AAFakeSecretToken99/sendMessage wgj_SecretJoinToken12345 failed",
			wantContains: []string{"POST https://api.telegram.org/bot[redacted]/sendMessage", "[redacted]", "failed"},
			wantAbsent:   []string{"123456:AAFakeSecretToken99", "wgj_SecretJoinToken12345"},
		},
		{
			name:         "masks_api_pat_token",
			input:        "Authorization failed for token wg_pat_AbCdEfGhIjKlMnOpQrStUvWxYz0123456789_- on /api/v1/nodes",
			wantContains: []string{"[redacted]", "/api/v1/nodes"},
			wantAbsent:   []string{"wg_pat_AbCdEfGhIjKlMnOpQrStUvWxYz0123456789_-"},
		},
		{
			name:         "masks_v1_and_v2_ciphertexts_without_false_positive_on_v1_prose",
			input:        "v1: ready; decrypt v1:YWJjZGVmZ2hpamts and v2:a1b2c3d4:YWJjZGVmZ2hpamts failed",
			wantContains: []string{"v1: ready;", "decrypt [redacted] and [redacted] failed"},
			wantAbsent:   []string{"YWJjZGVmZ2hpamts", "a1b2c3d4"},
		},
		{
			name:         "preserves_acme_authorization_prose",
			input:        "acme wait dns-01 authorization: status 400: DNS problem: NXDOMAIN looking up TXT for _acme-challenge.sub.example.com",
			wantContains: []string{"acme wait dns-01 authorization: status 400: DNS problem: NXDOMAIN"},
			wantAbsent:   []string{"[redacted]"},
		},
		{
			name:         "masks_leaked_auth_header_inside_acme_error",
			input:        "acme wait dns-01 authorization: Authorization: leaked-secret",
			wantContains: []string{"acme wait dns-01 authorization:", "Authorization: [redacted]"},
			wantAbsent:   []string{"leaked-secret"},
		},
		{
			name:         "redacts_stack_trace_completely",
			input:        "panic: goroutine 1 [running]:\n\t/srv/waygate/main.go:42",
			wantContains: []string{"[redacted]"},
			wantAbsent:   []string{"goroutine", "/srv/waygate"},
		},
		{
			name:         "masks_waygate_cookies_headers_and_sub_token_path",
			input:        "req failed waygate_session=sessSecret99 waygate_csrf=csrfSecret88 X-Waygate-Webhook-Token: hookSecret77 X-Waygate-CSRF: hdrCsrf66 GET https://sub.example.com/sub/AbCdEf0123456789xyz?format=clash",
			wantContains: []string{"req failed", "waygate_session=[redacted]", "waygate_csrf=[redacted]", "X-Waygate-Webhook-Token: [redacted]", "X-Waygate-CSRF: [redacted]", "https://sub.example.com/sub/[redacted]?format=clash"},
			wantAbsent:   []string{"sessSecret99", "csrfSecret88", "hookSecret77", "hdrCsrf66", "AbCdEf0123456789xyz"},
		},
		{
			name:         "masks_go_map_waygate_headers_and_preserves_short_sub_path",
			input:        "headers map[X-Waygate-Csrf:[tokA] X-Waygate-Webhook-Token:[tokB]] path /sub/short",
			wantContains: []string{"map[X-Waygate-Csrf:[redacted] X-Waygate-Webhook-Token:[redacted]]", "path /sub/short"},
			wantAbsent:   []string{"tokA", "tokB"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := MaskDiagnostic(tc.input, 512)
			assert.Equal(t, got, MaskDiagnostic(got, 512), "MaskDiagnostic must be idempotent")
			for _, want := range tc.wantContains {
				assert.Contains(t, got, want)
			}
			for _, forbid := range tc.wantAbsent {
				assert.NotContains(t, got, forbid)
			}
		})
	}
}

func TestMaskDiagnosticStandaloneSecretsCollapseCleanly(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "[redacted]", MaskDiagnostic("Bearer super-secret-token", 256))
	assert.Equal(t, "[redacted]", MaskDiagnostic("Bearer\nsplit-secret", 256))
	assert.Equal(t, "[redacted]", MaskDiagnostic("Authorization: my-secret", 256))
	assert.Equal(t, "[redacted]", MaskDiagnostic("Authorization: Bearer tok", 256))
	assert.Equal(t, "[redacted]", MaskDiagnostic("https://user:pass@example.com/hook", 256))
	assert.Equal(t, "[redacted]", MaskDiagnostic("https://user@example.com", 256))
	assert.Equal(t, "[redacted]", MaskDiagnostic("PrivateKey = abcdef", 256))
	assert.Equal(t, "[redacted]", MaskDiagnostic("hysteria2://pass@198.51.100.1:443", 256))
	assert.Equal(t, "[redacted]", MaskDiagnostic("tuic://uuid:pass@198.51.100.1:443", 256))
	assert.Equal(t, "[redacted]", MaskDiagnostic("anytls://pass@198.51.100.1:443", 256))
	assert.Equal(t, "[redacted]", MaskDiagnostic("waygate_session=sessSecret99", 256))
	assert.Equal(t, "[redacted]", MaskDiagnostic("waygate_csrf=csrfSecret88", 256))
	assert.Equal(t, "[redacted]", MaskDiagnostic("X-Waygate-Webhook-Token: hookSecret77", 256))
	assert.Equal(t, "[redacted]", MaskDiagnostic("X-Waygate-CSRF: hdrCsrf66", 256))
}

func TestContainsSecretDetectsNewProxySchemes(t *testing.T) {
	t.Parallel()

	for _, uri := range []string{
		"hysteria2://pass@198.51.100.1:443",
		"hy2://pass@198.51.100.1:443",
		"tuic://uuid:pass@198.51.100.1:443",
		"anytls://pass@198.51.100.1:443",
		"wireguard://privkey@198.51.100.1:51820",
		"vless://uuid@198.51.100.1:443",
		"vmess://eyJ2IjoiMiJ9",
		"trojan://pass@198.51.100.1:443",
		"ss://YWVzLTI1Ni1nY206cGFzcw@198.51.100.1:8388",
		"v2:01234567:YWJjZGVmZ2hpamts",
		"waygate_session=aaaa1111bbbb",
		"waygate_csrf=cccc2222dddd",
		"X-Waygate-Webhook-Token: eeee3333ffff",
		"X-Waygate-CSRF: gggg4444hhhh",
		"https://sub.example.com/sub/aaaa1111bbbb2222cccc",
	} {
		assert.Truef(t, ContainsSecret(uri), "expected ContainsSecret(%q) == true", uri)
	}
	assert.False(t, ContainsSecret("v1: ready"))
	assert.False(t, ContainsSecret("acme wait dns-01 authorization: status 400: NXDOMAIN"))
	assert.False(t, ContainsSecret("/sub/short"))
}

func TestSetSubPrefixRedactsCustomPathAndZeroAllocsWhenUnchanged(t *testing.T) {
	t.Cleanup(func() { SetSubPrefix("") })

	SetSubPrefix("/custom-feed/")
	assert.Equal(t, "custom-feed", CurrentSubPrefix())
	assert.True(t, ContainsSecret("https://sub.example.com/custom-feed/AbCdEf0123456789xyz"))
	masked := MaskDiagnostic("GET https://sub.example.com/custom-feed/AbCdEf0123456789xyz?format=singbox", 256)
	assert.Contains(t, masked, "/custom-feed/[redacted]?format=singbox")
	assert.NotContains(t, masked, "AbCdEf0123456789xyz")

	allocs := testing.AllocsPerRun(100, func() {
		SetSubPrefix("/custom-feed/")
	})
	assert.Zero(t, allocs)

	// Default /sub/ remains masked even with a custom prefix active.
	assert.True(t, ContainsSecret("https://sub.example.com/sub/AbCdEf0123456789xyz"))

	// Resetting to "sub" or "" clears custom matcher.
	SetSubPrefix("sub")
	assert.Empty(t, CurrentSubPrefix())
	assert.False(t, ContainsSecret("https://sub.example.com/custom-feed/AbCdEf0123456789xyz"))
}
