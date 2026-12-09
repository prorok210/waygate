package upstream

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func generateTestKey32(t *testing.T) []byte {
	t.Helper()
	b := make([]byte, 32)
	_, err := rand.Read(b)
	require.NoError(t, err)
	b[0] |= 1 // guarantee non-zero
	return b
}

func generateTestWGKey(t *testing.T) string {
	t.Helper()
	return base64.StdEncoding.EncodeToString(generateTestKey32(t))
}

func generateTestRealityPubKey(t *testing.T) string {
	t.Helper()
	return base64.RawURLEncoding.EncodeToString(generateTestKey32(t))
}

func assertNoSecretLeak(t *testing.T, parsed *ParsedUpstream, secrets ...string) {
	t.Helper()
	summaryBytes, err := json.Marshal(parsed.Summary)
	require.NoError(t, err)
	summaryStr := string(summaryBytes)
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		assert.NotContains(t, summaryStr, secret, "secret leaked into Summary JSON")
		assert.NotContains(t, parsed.Name, secret, "secret leaked into ParsedUpstream.Name")
	}
}

func TestParseAndValidate_AllSevenProtocols(t *testing.T) {
	t.Parallel()

	const testUUID = "11111111-2222-4333-8444-555555555555"
	realityPub := generateTestRealityPubKey(t)
	wgPriv := generateTestWGKey(t)
	wgPub := generateTestWGKey(t)
	wgPSK := generateTestWGKey(t)

	t.Run("vless_reality_xhttp", func(t *testing.T) {
		t.Parallel()
		raw := fmt.Sprintf(
			"vless://%s@203.0.113.10:443?encryption=none&security=reality&sni=cdn.example.com&fp=chrome&pbk=%s&sid=01ab23cd&spx=%%2F&type=xhttp&path=%%2Fxhttp&host=cdn.example.com&mode=stream-one#Exit%%20Node%%201",
			testUUID, realityPub,
		)
		parsed, err := ParseAndValidate(raw, ValidateOptions{})
		require.NoError(t, err)
		assert.Equal(t, ProtocolVLESS, parsed.Protocol)
		assert.Equal(t, "Exit Node 1", parsed.Name)
		assert.Equal(t, Summary{
			Protocol:  ProtocolVLESS,
			Host:      "203.0.113.10",
			Port:      443,
			Transport: "xhttp",
			Security:  "reality",
			SNI:       "cdn.example.com",
		}, parsed.Summary)
		assertNoSecretLeak(t, parsed, testUUID, realityPub)

		// Round-trip via ParseNormalized
		reparsed, err := ParseNormalized(parsed.NormalizedConfig, ValidateOptions{})
		require.NoError(t, err)
		assert.Equal(t, parsed.NormalizedConfig, reparsed.NormalizedConfig)
	})

	t.Run("vless_tls_vision_tcp", func(t *testing.T) {
		t.Parallel()
		raw := fmt.Sprintf(
			"vless://%s@exit.example.com:443?security=tls&sni=exit.example.com&fp=firefox&flow=xtls-rprx-vision&type=tcp",
			testUUID,
		)
		parsed, err := ParseAndValidate(raw, ValidateOptions{})
		require.NoError(t, err)
		assert.Equal(t, "tls", parsed.Summary.Security)
		assert.Equal(t, "tcp", parsed.Summary.Transport)
		assert.Equal(t, "exit.example.com", parsed.Summary.SNI)
		assertNoSecretLeak(t, parsed, testUUID)
	})

	t.Run("vmess_ws_tls", func(t *testing.T) {
		t.Parallel()
		payload := map[string]any{
			"v":    "2",
			"ps":   "VMess Test Node",
			"add":  "198.51.100.20",
			"port": "443",
			"id":   testUUID,
			"aid":  "0",
			"scy":  "aes-128-gcm",
			"net":  "ws",
			"type": "none",
			"host": "ws.example.com",
			"path": "/ws",
			"tls":  "tls",
			"sni":  "ws.example.com",
			"fp":   "chrome",
		}
		rawJSON, err := json.Marshal(payload)
		require.NoError(t, err)
		raw := "vmess://" + base64.StdEncoding.EncodeToString(rawJSON)
		parsed, err := ParseAndValidate(raw, ValidateOptions{})
		require.NoError(t, err)
		assert.Equal(t, ProtocolVMess, parsed.Protocol)
		assert.Equal(t, "VMess Test Node", parsed.Name)
		assert.Equal(t, "198.51.100.20", parsed.Summary.Host)
		assert.Equal(t, 443, parsed.Summary.Port)
		assert.Equal(t, "ws", parsed.Summary.Transport)
		assert.Equal(t, "tls", parsed.Summary.Security)
		assert.Equal(t, "ws.example.com", parsed.Summary.SNI)
		assertNoSecretLeak(t, parsed, testUUID)
	})

	t.Run("vmess_numeric_port_grpc", func(t *testing.T) {
		t.Parallel()
		payload := map[string]any{
			"v":    2,
			"add":  "2001:db8::20",
			"port": 8443,
			"id":   testUUID,
			"aid":  0,
			"net":  "grpc",
			"type": "multi",
			"path": "vmess-svc",
			"tls":  "tls",
			"sni":  "grpc.example.com",
		}
		rawJSON, err := json.Marshal(payload)
		require.NoError(t, err)
		raw := "vmess://" + base64.RawURLEncoding.EncodeToString(rawJSON)
		parsed, err := ParseAndValidate(raw, ValidateOptions{})
		require.NoError(t, err)
		assert.Equal(t, "2001:db8::20", parsed.Summary.Host)
		assert.Equal(t, 8443, parsed.Summary.Port)
		assert.Equal(t, "grpc", parsed.Summary.Transport)
		assertNoSecretLeak(t, parsed, testUUID)
	})

	t.Run("trojan_tls_grpc", func(t *testing.T) {
		t.Parallel()
		secret := "trojan-secret-pass-99"
		raw := fmt.Sprintf("trojan://%s@192.0.2.15:443?security=tls&sni=tr.example.com&fp=safari&type=grpc&serviceName=trsvc#Trojan1", secret)
		parsed, err := ParseAndValidate(raw, ValidateOptions{})
		require.NoError(t, err)
		assert.Equal(t, ProtocolTrojan, parsed.Protocol)
		assert.Equal(t, "Trojan1", parsed.Name)
		assert.Equal(t, "tls", parsed.Summary.Security)
		assert.Equal(t, "grpc", parsed.Summary.Transport)
		assert.Equal(t, "tr.example.com", parsed.Summary.SNI)
		assertNoSecretLeak(t, parsed, secret)
	})

	t.Run("shadowsocks_sip002_all_ciphers", func(t *testing.T) {
		t.Parallel()
		ciphers := []string{
			"aes-128-gcm",
			"aes-256-gcm",
			"chacha20-ietf-poly1305",
			"2022-blake3-aes-128-gcm",
			"2022-blake3-aes-256-gcm",
			"2022-blake3-chacha20-poly1305",
		}
		for _, cipher := range ciphers {
			pass := "ss-pass:with:colon"
			userinfo := base64.RawURLEncoding.EncodeToString([]byte(cipher + ":" + pass))
			raw := fmt.Sprintf("ss://%s@203.0.113.40:8388#SS+%s", userinfo, cipher)
			parsed, err := ParseAndValidate(raw, ValidateOptions{})
			require.NoError(t, err, "cipher %s", cipher)
			assert.Equal(t, ProtocolShadowsocks, parsed.Protocol)
			assert.Equal(t, cipher, parsed.Summary.Security)
			assert.Equal(t, "SS+"+cipher, parsed.Name)
			assertNoSecretLeak(t, parsed, pass, userinfo)
		}
	})

	t.Run("shadowsocks_legacy_ipv4_and_ipv6", func(t *testing.T) {
		t.Parallel()
		pass := "legacy@pass:word"
		legacyV4 := "ss://" + base64.StdEncoding.EncodeToString([]byte("chacha20-ietf-poly1305:"+pass+"@198.51.100.41:8388")) + "#LegacyV4"
		parsed, err := ParseAndValidate(legacyV4, ValidateOptions{})
		require.NoError(t, err)
		assert.Equal(t, "198.51.100.41", parsed.Summary.Host)
		assert.Equal(t, 8388, parsed.Summary.Port)
		assert.Equal(t, "chacha20-ietf-poly1305", parsed.Summary.Security)
		assertNoSecretLeak(t, parsed, pass)

		legacyV6 := "ss://" + base64.RawStdEncoding.EncodeToString([]byte("aes-256-gcm:"+pass+"@[2001:db8::41]:8388"))
		parsedV6, err := ParseAndValidate(legacyV6, ValidateOptions{})
		require.NoError(t, err)
		assert.Equal(t, "2001:db8::41", parsedV6.Summary.Host)
		assert.Equal(t, 8388, parsedV6.Summary.Port)
		assertNoSecretLeak(t, parsedV6, pass)
	})

	t.Run("socks5_and_socks", func(t *testing.T) {
		t.Parallel()
		pass := "socks-secret-pass"
		p1, err := ParseAndValidate("socks5://proxyuser:"+pass+"@203.0.113.50:1080#SocksAuth", ValidateOptions{})
		require.NoError(t, err)
		assert.Equal(t, ProtocolSOCKS, p1.Protocol)
		assert.Equal(t, 1080, p1.Summary.Port)
		assert.Equal(t, "none", p1.Summary.Security)
		assertNoSecretLeak(t, p1, "proxyuser", pass)

		p2, err := ParseAndValidate("socks://192.0.2.50:1080", ValidateOptions{})
		require.NoError(t, err)
		assert.Equal(t, ProtocolSOCKS, p2.Protocol)
		assert.Equal(t, "socks-192.0.2.50:1080", p2.Name)

		p3, err := ParseAndValidate("socks5h://proxyuser:"+pass+"@proxy.example.com:1080#Socks5hAuth", ValidateOptions{})
		require.NoError(t, err)
		assert.Equal(t, ProtocolSOCKS, p3.Protocol)
		assert.Equal(t, "Socks5hAuth", p3.Name)
		assert.Equal(t, "proxy.example.com", p3.Summary.Host)
		assert.Equal(t, 1080, p3.Summary.Port)
		assert.Equal(t, "none", p3.Summary.Security)
		assertNoSecretLeak(t, p3, "proxyuser", pass)

		p4, err := ParseAndValidate("SOCKS5H://198.51.100.50:1080", ValidateOptions{})
		require.NoError(t, err)
		assert.Equal(t, ProtocolSOCKS, p4.Protocol)
		assert.Equal(t, "socks-198.51.100.50:1080", p4.Name)
	})

	t.Run("http_and_https", func(t *testing.T) {
		t.Parallel()
		pass := "http-secret-pass"
		pHTTP, err := ParseAndValidate("http://alice:"+pass+"@198.51.100.60:8080#HTTP1", ValidateOptions{})
		require.NoError(t, err)
		assert.Equal(t, ProtocolHTTP, pHTTP.Protocol)
		assert.Equal(t, "none", pHTTP.Summary.Security)
		assertNoSecretLeak(t, pHTTP, "alice", pass)

		pHTTPS, err := ParseAndValidate("https://proxy.example.com:8443?sni=proxy.example.com&fp=chrome#HTTPS1", ValidateOptions{})
		require.NoError(t, err)
		assert.Equal(t, ProtocolHTTP, pHTTPS.Protocol)
		assert.Equal(t, "tls", pHTTPS.Summary.Security)
		assert.Equal(t, "proxy.example.com", pHTTPS.Summary.SNI)
	})

	t.Run("wireguard_ini", func(t *testing.T) {
		t.Parallel()
		raw := fmt.Sprintf(`
# WireGuard exit config
[Interface]
PrivateKey = %s
Address = 10.250.0.2/32, fd00:db8::2/128
MTU = 1380
Reserved = 12, 34, 56

[Peer]
PublicKey = %s
PresharedKey = %s
Endpoint = 203.0.113.70:51820
AllowedIPs = 0.0.0.0/0, ::/0
PersistentKeepalive = 25
`, wgPriv, wgPub, wgPSK)

		parsed, err := ParseAndValidate(raw, ValidateOptions{})
		require.NoError(t, err)
		assert.Equal(t, ProtocolWireGuard, parsed.Protocol)
		assert.Equal(t, Summary{
			Protocol:  ProtocolWireGuard,
			Host:      "203.0.113.70",
			Port:      51820,
			Transport: "udp",
			Security:  "wireguard",
		}, parsed.Summary)
		assertNoSecretLeak(t, parsed, wgPriv, wgPub, wgPSK)
	})
}

func TestParseAndValidate_RejectNestedProxyChains(t *testing.T) {
	t.Parallel()

	const testUUID = "11111111-2222-4333-8444-555555555555"
	wgPriv := generateTestWGKey(t)
	wgPub := generateTestWGKey(t)

	vmessNested, err := json.Marshal(map[string]any{
		"v": "2", "add": "203.0.113.10", "port": 443, "id": testUUID,
		"proxySettings": map[string]any{"tag": "hop-1"},
	})
	require.NoError(t, err)
	vmessDialer, err := json.Marshal(map[string]any{
		"v": "2", "add": "203.0.113.10", "port": 443, "id": testUUID,
		"dialerProxy": "hop-1",
	})
	require.NoError(t, err)
	vmessRelay, err := json.Marshal(map[string]any{
		"v": "2", "add": "203.0.113.10", "port": 443, "id": testUUID,
		"relay": "hop-1",
	})
	require.NoError(t, err)

	cases := []struct {
		name string
		raw  string
	}{
		{"vless_proxySettings", "vless://" + testUUID + "@203.0.113.10:443?proxySettings=hop1"},
		{"vless_dialerProxy", "vless://" + testUUID + "@203.0.113.10:443?dialerProxy=hop1"},
		{"vless_chain", "vless://" + testUUID + "@203.0.113.10:443?chain=hop1"},
		{"vless_proxy", "vless://" + testUUID + "@203.0.113.10:443?proxy=socks5://203.0.113.11:1080"},
		{"trojan_dialer_proxy", "trojan://pass123@203.0.113.10:443?dialer_proxy=hop1"},
		{"ss_proxy", "ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:pass123")) + "@203.0.113.10:8388?proxy=hop1"},
		{"socks_chain", "socks5://203.0.113.10:1080?chain=hop1"},
		{"http_relay", "http://203.0.113.10:8080?relay=hop1"},
		{"vmess_proxySettings", "vmess://" + base64.StdEncoding.EncodeToString(vmessNested)},
		{"vmess_dialerProxy", "vmess://" + base64.StdEncoding.EncodeToString(vmessDialer)},
		{"vmess_relay", "vmess://" + base64.StdEncoding.EncodeToString(vmessRelay)},
		{"wireguard_dialerProxy", fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.2/32\nDialerProxy = hop1\n\n[Peer]\nPublicKey = %s\nEndpoint = 203.0.113.10:51820\n", wgPriv, wgPub)},
		{"wireguard_proxy_section", fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.2/32\n\n[Peer]\nPublicKey = %s\nEndpoint = 203.0.113.10:51820\n\n[Proxy]\nTag = hop1\n", wgPriv, wgPub)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseAndValidate(tc.raw, ValidateOptions{})
			require.ErrorIs(t, err, ErrNestedProxyChain)
		})
	}
}

func TestParseAndValidate_InvalidCredentialsAndProtocolsAndNoErrorLeak(t *testing.T) {
	t.Parallel()

	wgPriv := generateTestWGKey(t)
	wgPub := generateTestWGKey(t)
	zeroKey := base64.StdEncoding.EncodeToString(make([]byte, 32))
	shortKey := base64.StdEncoding.EncodeToString(make([]byte, 16))
	canarySecret := "SUPER-SECRET-CANARY-998877"

	cases := []struct {
		name   string
		raw    string
		wantIs error
	}{
		{"empty_input", "   ", ErrInvalidConfig},
		{"unknown_protocol", "hysteria2://" + canarySecret + "@203.0.113.10:443", ErrUnsupportedProtocol},
		{"vless_bad_uuid", "vless://not-a-uuid-" + canarySecret + "@203.0.113.10:443", ErrInvalidCredentials},
		{"vless_missing_uuid", "vless://203.0.113.10:443", ErrInvalidCredentials},
		{"vless_reality_missing_pbk", "vless://11111111-2222-4333-8444-555555555555@203.0.113.10:443?security=reality&sni=example.com", ErrInvalidCredentials},
		{"vless_reality_missing_sni", "vless://11111111-2222-4333-8444-555555555555@203.0.113.10:443?security=reality&pbk=" + generateTestRealityPubKey(t), ErrInvalidConfig},
		{"vless_allow_insecure", "vless://11111111-2222-4333-8444-555555555555@203.0.113.10:443?security=tls&sni=example.com&allowInsecure=1", ErrInvalidConfig},
		{"vmess_bad_base64", "vmess://!!!not-base64-" + canarySecret, ErrInvalidConfig},
		{"vmess_bad_uuid", "vmess://" + base64.StdEncoding.EncodeToString([]byte(`{"add":"203.0.113.10","port":443,"id":"`+canarySecret+`"}`)), ErrInvalidCredentials},
		{"trojan_missing_password", "trojan://203.0.113.10:443", ErrInvalidCredentials},
		{"trojan_empty_password", "trojan://@203.0.113.10:443", ErrInvalidCredentials},
		{"ss_weak_cipher", "ss://" + base64.RawURLEncoding.EncodeToString([]byte("rc4-md5:"+canarySecret)) + "@203.0.113.10:8388", ErrInvalidConfig},
		{"ss_empty_password", "ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:")) + "@203.0.113.10:8388", ErrInvalidCredentials},
		{"socks_missing_pass", "socks5://" + canarySecret + "@203.0.113.10:1080", ErrInvalidCredentials},
		{"socks_empty_user", "socks5://:" + canarySecret + "@203.0.113.10:1080", ErrInvalidCredentials},
		{"socks5h_missing_pass", "socks5h://" + canarySecret + "@203.0.113.10:1080", ErrInvalidCredentials},
		{"socks5h_loopback", "socks5h://user:" + canarySecret + "@127.0.0.1:1080", ErrForbiddenAddress},
		{"http_missing_pass", "http://" + canarySecret + "@203.0.113.10:8080", ErrInvalidCredentials},
		{"http_malformed_url_no_leak", "http://user:" + canarySecret + "@203.0.113.10:8080/%zz", ErrInvalidConfig},
		{"wg_short_private_key", fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.2/32\n\n[Peer]\nPublicKey = %s\nEndpoint = 203.0.113.10:51820\n", shortKey, wgPub), ErrInvalidCredentials},
		{"wg_zero_private_key", fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.2/32\n\n[Peer]\nPublicKey = %s\nEndpoint = 203.0.113.10:51820\n", zeroKey, wgPub), ErrInvalidCredentials},
		{"wg_invalid_base64_pub", fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.2/32\n\n[Peer]\nPublicKey = not-valid-base64-%s\nEndpoint = 203.0.113.10:51820\n", wgPriv, canarySecret), ErrInvalidCredentials},
		{"wg_same_priv_pub", fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.2/32\n\n[Peer]\nPublicKey = %s\nEndpoint = 203.0.113.10:51820\n", wgPriv, wgPriv), ErrInvalidCredentials},
		{"wg_postup_command_rejected", fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.2/32\nPostUp = echo %s\n\n[Peer]\nPublicKey = %s\nEndpoint = 203.0.113.10:51820\n", wgPriv, canarySecret, wgPub), ErrInvalidConfig},
		{"wg_loopback_endpoint", fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.2/32\n\n[Peer]\nPublicKey = %s\nEndpoint = 127.0.0.1:51820\n", wgPriv, wgPub), ErrForbiddenAddress},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseAndValidate(tc.raw, ValidateOptions{})
			require.ErrorIs(t, err, tc.wantIs)
			assert.NotContains(t, err.Error(), canarySecret)
			assert.NotContains(t, err.Error(), wgPriv)
		})
	}
}

func TestParseAndValidate_AdditionalEdgeCases(t *testing.T) {
	t.Parallel()

	const testUUID = "11111111-2222-4333-8444-555555555555"
	wgPriv := generateTestWGKey(t)
	wgPub := generateTestWGKey(t)

	// VLESS flow with non-tcp or security=none must fail.
	_, err := ParseAndValidate("vless://"+testUUID+"@203.0.113.10:443?security=tls&sni=example.com&type=ws&flow=xtls-rprx-vision", ValidateOptions{})
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = ParseAndValidate("vless://"+testUUID+"@203.0.113.10:443?security=none&sni=example.com", ValidateOptions{})
	require.ErrorIs(t, err, ErrInvalidConfig)
	// Duplicate query parameter must fail.
	_, err = ParseAndValidate("vless://"+testUUID+"@203.0.113.10:443?security=tls&security=none", ValidateOptions{})
	require.ErrorIs(t, err, ErrInvalidConfig)

	// SIP022 direct 2022-blake3-* format.
	rawSIP022 := "ss://2022-blake3-aes-256-gcm:test-psk-value@203.0.113.42:8388#SIP022"
	parsedSS, err := ParseAndValidate(rawSIP022, ValidateOptions{})
	require.NoError(t, err)
	assert.Equal(t, "2022-blake3-aes-256-gcm", parsedSS.Summary.Security)
	assertNoSecretLeak(t, parsedSS, "test-psk-value")

	// WireGuard with base64 Reserved (3 bytes) and DNS + defaults for MTU/AllowedIPs.
	resB64 := base64.StdEncoding.EncodeToString([]byte{7, 8, 9})
	rawWG := fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.5/32\nDNS = 192.0.2.53\nReserved = %s\n\n[Peer]\nPublicKey = %s\nEndpoint = wg.example.com:51820\n", wgPriv, resB64, wgPub)
	parsedWG, err := ParseAndValidate(rawWG, ValidateOptions{})
	require.NoError(t, err)
	outWG, err := parsedWG.BuildXrayOutbound("egress-9")
	require.NoError(t, err)
	assert.Contains(t, string(outWG), `"reserved":[7,8,9]`)
	assert.Contains(t, string(outWG), `"mtu":1420`)
	assert.Contains(t, string(outWG), `"noKernelTun":true`)

	// WireGuard bad MTU, duplicate section, and missing Peer.
	badWGMTU := fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.5/32\nMTU = 500\n\n[Peer]\nPublicKey = %s\nEndpoint = 203.0.113.10:51820\n", wgPriv, wgPub)
	_, err = ParseAndValidate(badWGMTU, ValidateOptions{})
	require.ErrorIs(t, err, ErrInvalidConfig)
	dupPeer := fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.5/32\n\n[Peer]\nPublicKey = %s\nEndpoint = 203.0.113.10:51820\n\n[Peer]\nPublicKey = %s\nEndpoint = 203.0.113.11:51820\n", wgPriv, wgPub, generateTestWGKey(t))
	_, err = ParseAndValidate(dupPeer, ValidateOptions{})
	require.ErrorIs(t, err, ErrInvalidConfig)

	// ParseNormalized rejects dual-protocol specs, unknown fields, and nested proxy fields.
	_, err = ParseNormalized(`{"v":1,"protocol":"socks","host":"203.0.113.10","port":1080,"socks":{},"http":{}}`, ValidateOptions{})
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = ParseNormalized(`{"v":1,"protocol":"socks","host":"203.0.113.10","port":1080,"socks":{},"unknownField":1}`, ValidateOptions{})
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = ParseNormalized(`{"v":1,"protocol":"socks","host":"203.0.113.10","port":1080,"socks":{},"dialerProxy":"hop1"}`, ValidateOptions{})
	require.ErrorIs(t, err, ErrNestedProxyChain)
}

func TestParseAndValidate_VLESSXHTTPExtra(t *testing.T) {
	t.Parallel()

	const testUUID = "11111111-2222-4333-8444-555555555555"
	realityPub := generateTestRealityPubKey(t)
	baseXHTTP := fmt.Sprintf("vless://%s@203.0.113.10:443?encryption=none&security=reality&sni=cdn.example.com&fp=chrome&pbk=%s&sid=01ab&type=xhttp&mode=stream-one&path=%%2Fxhttp", testUUID, realityPub)

	t.Run("valid_extra_variants", func(t *testing.T) {
		t.Parallel()
		validExtras := []struct {
			name    string
			encoded string
		}{
			{"xPaddingBytes_range", "%7B%22xPaddingBytes%22%3A%22100-1000%22%7D"},
			{"xPaddingBytes_zero_string", "%7B%22xPaddingBytes%22%3A%220%22%7D"},
			{"xPaddingBytes_int", "%7B%22xPaddingBytes%22%3A500%7D"},
			{"empty_object", "%7B%7D"},
			{"empty_param", ""},
			{"full_3xui_extra", "%7B%22xPaddingBytes%22%3A%22100-1000%22%2C%22noGRPCHeader%22%3Afalse%2C%22noSSEHeader%22%3Afalse%2C%22scMaxEachPostBytes%22%3A1000000%2C%22scMinPostsIntervalMs%22%3A30%2C%22scMaxBufferedPosts%22%3A30%2C%22xmux%22%3A%7B%22maxConcurrency%22%3A%2216-32%22%2C%22maxConnections%22%3A0%2C%22cMaxReuseTimes%22%3A0%2C%22hMaxRequestTimes%22%3A%22600-900%22%2C%22hMaxReusableSecs%22%3A%221800-3000%22%2C%22hKeepAlivePeriod%22%3A0%7D%7D"},
		}
		for _, tc := range validExtras {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				raw := baseXHTTP + "&extra=" + tc.encoded
				parsed, err := ParseAndValidate(raw, ValidateOptions{})
				require.NoError(t, err)
				reparsed, err := ParseNormalized(parsed.NormalizedConfig, ValidateOptions{})
				require.NoError(t, err)
				assert.Equal(t, parsed.NormalizedConfig, reparsed.NormalizedConfig)
				assertNoSecretLeak(t, parsed, testUUID, realityPub)
			})
		}
	})

	t.Run("reject_malicious_and_invalid_extra", func(t *testing.T) {
		t.Parallel()
		const canary = "SECRET-EXTRA-CANARY-4455"
		badCases := []struct {
			name   string
			raw    string
			wantIs error
		}{
			{
				name:   "downloadSettings_top_level",
				raw:    baseXHTTP + "&extra=" + "%7B%22xPaddingBytes%22%3A%22100-1000%22%2C%22downloadSettings%22%3A%7B%22address%22%3A%22127.0.0.1%22%2C%22port%22%3A80%7D%7D",
				wantIs: ErrNestedProxyChain,
			},
			{
				name:   "downloadSettings_inside_xmux",
				raw:    baseXHTTP + "&extra=" + "%7B%22xmux%22%3A%7B%22downloadSettings%22%3A%7B%22address%22%3A%22127.0.0.1%22%7D%7D%7D",
				wantIs: ErrNestedProxyChain,
			},
			{
				name:   "proxySettings_in_extra",
				raw:    baseXHTTP + "&extra=" + "%7B%22proxySettings%22%3A%7B%22tag%22%3A%22hop-1%22%7D%7D",
				wantIs: ErrNestedProxyChain,
			},
			{
				name:   "dialerProxy_in_extra",
				raw:    baseXHTTP + "&extra=" + "%7B%22dialerProxy%22%3A%22hop-1%22%7D",
				wantIs: ErrNestedProxyChain,
			},
			{
				name:   "sockopt_dialerProxy_in_extra",
				raw:    baseXHTTP + "&extra=" + "%7B%22sockopt%22%3A%7B%22dialerProxy%22%3A%22hop-1%22%7D%7D",
				wantIs: ErrNestedProxyChain,
			},
			{
				name:   "sockopt_without_dialerProxy_rejected",
				raw:    baseXHTTP + "&extra=" + "%7B%22sockopt%22%3A%7B%22mark%22%3A255%7D%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "unknown_top_level_key",
				raw:    baseXHTTP + "&extra=" + "%7B%22unknownKey%22%3A%22" + canary + "%22%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "headers_key_rejected",
				raw:    baseXHTTP + "&extra=" + "%7B%22headers%22%3A%7B%22Host%22%3A%22evil.example.com%22%7D%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "case_mismatch_key_rejected",
				raw:    baseXHTTP + "&extra=" + "%7B%22XPADDINGBYTES%22%3A%22100-1000%22%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "duplicate_key_rejected",
				raw:    baseXHTTP + "&extra=" + "%7B%22xPaddingBytes%22%3A%22100-1000%22%2C%22xPaddingBytes%22%3A%22200-300%22%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "xmux_unknown_key_rejected",
				raw:    baseXHTTP + "&extra=" + "%7B%22xmux%22%3A%7B%22unknown%22%3A1%7D%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "xmux_duplicate_key_rejected",
				raw:    baseXHTTP + "&extra=" + "%7B%22xmux%22%3A%7B%22maxConnections%22%3A1%2C%22maxConnections%22%3A2%7D%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "xmux_null_rejected",
				raw:    baseXHTTP + "&extra=" + "%7B%22xmux%22%3Anull%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "non_object_array",
				raw:    baseXHTTP + "&extra=" + "%5B%5D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "non_object_null",
				raw:    baseXHTTP + "&extra=null",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "trailing_json_object",
				raw:    baseXHTTP + "&extra=" + "%7B%22xPaddingBytes%22%3A%22100-1000%22%7D%7B%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "inverted_range",
				raw:    baseXHTTP + "&extra=" + "%7B%22xPaddingBytes%22%3A%221000-100%22%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "negative_range",
				raw:    baseXHTTP + "&extra=" + "%7B%22xPaddingBytes%22%3A%22-10-100%22%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "leading_zero_range",
				raw:    baseXHTTP + "&extra=" + "%7B%22xPaddingBytes%22%3A%220100-1000%22%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "out_of_bounds_padding",
				raw:    baseXHTTP + "&extra=" + "%7B%22xPaddingBytes%22%3A999999%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "float_padding",
				raw:    baseXHTTP + "&extra=" + "%7B%22xPaddingBytes%22%3A100.5%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "string_bool_rejected",
				raw:    baseXHTTP + "&extra=" + "%7B%22noGRPCHeader%22%3A%22true%22%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "scMaxBufferedPosts_negative",
				raw:    baseXHTTP + "&extra=" + "%7B%22scMaxBufferedPosts%22%3A-1%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "scMaxBufferedPosts_string",
				raw:    baseXHTTP + "&extra=" + "%7B%22scMaxBufferedPosts%22%3A%2230%22%7D",
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "extra_on_non_xhttp_tcp",
				raw:    fmt.Sprintf("vless://%s@203.0.113.10:443?security=tls&sni=cdn.example.com&type=tcp&extra=%%7B%%22xPaddingBytes%%22%%3A%%22100-1000%%22%%7D", testUUID),
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "extra_on_non_xhttp_ws",
				raw:    fmt.Sprintf("vless://%s@203.0.113.10:443?security=tls&sni=cdn.example.com&type=ws&extra=%%7B%%7D", testUUID),
				wantIs: ErrInvalidConfig,
			},
			{
				name:   "oversized_extra",
				raw:    baseXHTTP + "&extra=%7B%22xPaddingBytes%22%3A%22" + strings.Repeat("1", MaxXHTTPExtraBytes+1) + "%22%7D",
				wantIs: ErrInvalidConfig,
			},
		}

		for _, tc := range badCases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				_, err := ParseAndValidate(tc.raw, ValidateOptions{})
				require.ErrorIs(t, err, tc.wantIs)
				assert.NotContains(t, err.Error(), canary)
				assert.NotContains(t, err.Error(), testUUID)
			})
		}
	})

	t.Run("parse_normalized_revalidates_xhttp_extra", func(t *testing.T) {
		t.Parallel()
		// xhttp_extra on non-xhttp transport must fail closed.
		nonXHTTP := `{"v":1,"protocol":"vless","host":"203.0.113.10","port":443,"vless":{"uuid":"` + testUUID + `","stream":{"network":"tcp","security":"tls","sni":"cdn.example.com","xhttp_extra":{"x_padding_bytes":"100-1000"}}}}`
		_, err := ParseNormalized(nonXHTTP, ValidateOptions{})
		require.ErrorIs(t, err, ErrInvalidConfig)
		// Inverted x_padding_bytes in normalized JSON must fail closed.
		badRange := `{"v":1,"protocol":"vless","host":"203.0.113.10","port":443,"vless":{"uuid":"` + testUUID + `","stream":{"network":"xhttp","security":"tls","sni":"cdn.example.com","xhttp_extra":{"x_padding_bytes":"1000-100"}}}}`
		_, err = ParseNormalized(badRange, ValidateOptions{})
		require.ErrorIs(t, err, ErrInvalidConfig)
	})
}

func TestParseAndValidate_InsecureTLSFlags(t *testing.T) {
	t.Parallel()

	const testUUID = "11111111-2222-4333-8444-555555555555"

	buildVMessURI := func(extra map[string]any) string {
		payload := map[string]any{
			"v":    "2",
			"ps":   "🇦🇹[www.example.com] V2Ray VMess",
			"add":  "203.0.113.25",
			"port": "1270",
			"id":   testUUID,
			"aid":  "0",
			"scy":  "auto",
			"net":  "tcp",
			"type": "none",
			"host": "",
			"path": "",
			"tls":  "tls",
			"sni":  "node.example.com",
			"alpn": "",
		}
		for k, v := range extra {
			payload[k] = v
		}
		rawJSON, err := json.Marshal(payload)
		require.NoError(t, err)
		return "vmess://" + base64.StdEncoding.EncodeToString(rawJSON)
	}

	safeVMessCases := []struct {
		name  string
		extra map[string]any
	}{
		{"skip_cert_verify_false_bool", map[string]any{"skip-cert-verify": false}},
		{"skip_cert_verify_snake_false_str", map[string]any{"skip_cert_verify": "false"}},
		{"allow_insecure_zero_int", map[string]any{"allowInsecure": 0}},
		{"allow_insecure_snake_zero_str", map[string]any{"allow_insecure": "0"}},
		{"insecure_false_bool", map[string]any{"insecure": false}},
		{"skip_cert_verify_empty_str", map[string]any{"skip-cert-verify": ""}},
		{"skip_cert_verify_null", map[string]any{"skip-cert-verify": nil}},
	}

	for _, tc := range safeVMessCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			parsed, err := ParseAndValidate(buildVMessURI(tc.extra), ValidateOptions{})
			require.NoError(t, err)
			assert.Equal(t, ProtocolVMess, parsed.Protocol)
			assert.Equal(t, "tls", parsed.Summary.Security)
			assert.Equal(t, "tcp", parsed.Summary.Transport)
			assert.Equal(t, "node.example.com", parsed.Summary.SNI)
			assertNoSecretLeak(t, parsed, testUUID)

			outbound, err := parsed.BuildXrayOutbound("egress-1")
			require.NoError(t, err)
			assert.NotContains(t, string(outbound), "allowInsecure")
		})
	}

	rejectedVMessCases := []struct {
		name  string
		extra map[string]any
	}{
		{"skip_cert_verify_true_bool", map[string]any{"skip-cert-verify": true}},
		{"skip_cert_verify_true_str", map[string]any{"skip-cert-verify": "true"}},
		{"skip_cert_verify_snake_one_int", map[string]any{"skip_cert_verify": 1}},
		{"allow_insecure_true_bool", map[string]any{"allowInsecure": true}},
		{"allow_insecure_snake_one_str", map[string]any{"allow_insecure": "1"}},
		{"insecure_true_bool", map[string]any{"insecure": true}},
	}

	for _, tc := range rejectedVMessCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseAndValidate(buildVMessURI(tc.extra), ValidateOptions{})
			require.ErrorIs(t, err, ErrInsecureTLS)
			require.ErrorIs(t, err, ErrInvalidConfig)
			assert.NotContains(t, err.Error(), testUUID)
		})
	}

	invalidBoolVMessCases := []struct {
		name  string
		extra map[string]any
	}{
		{"skip_cert_verify_invalid_str", map[string]any{"skip-cert-verify": "maybe"}},
		{"skip_cert_verify_invalid_int", map[string]any{"skip-cert-verify": 2}},
	}

	for _, tc := range invalidBoolVMessCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseAndValidate(buildVMessURI(tc.extra), ValidateOptions{})
			require.ErrorIs(t, err, ErrInvalidConfig)
			require.NotErrorIs(t, err, ErrInsecureTLS)
			assert.NotContains(t, err.Error(), testUUID)
		})
	}

	safeQueryURIs := []struct {
		name string
		raw  string
	}{
		{"vless_skip_cert_verify_false", fmt.Sprintf("vless://%s@203.0.113.10:443?security=tls&sni=example.com&skip-cert-verify=false", testUUID)},
		{"trojan_allow_insecure_0", "trojan://trojan-pass-1@203.0.113.10:443?security=tls&sni=example.com&allowInsecure=0"},
		{"https_insecure_false", "https://proxy.example.com:8443?sni=proxy.example.com&insecure=false"},
	}

	for _, tc := range safeQueryURIs {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			parsed, err := ParseAndValidate(tc.raw, ValidateOptions{})
			require.NoError(t, err)
			outbound, err := parsed.BuildXrayOutbound("egress-1")
			require.NoError(t, err)
			assert.NotContains(t, string(outbound), "allowInsecure")
		})
	}

	rejectedQueryURIs := []struct {
		name string
		raw  string
	}{
		{"vless_skip_cert_verify_true", fmt.Sprintf("vless://%s@203.0.113.10:443?security=tls&sni=example.com&skip-cert-verify=true", testUUID)},
		{"trojan_allow_insecure_1", "trojan://trojan-pass-1@203.0.113.10:443?security=tls&sni=example.com&allowInsecure=1"},
		{"https_insecure_true", "https://proxy.example.com:8443?sni=proxy.example.com&insecure=true"},
	}

	for _, tc := range rejectedQueryURIs {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseAndValidate(tc.raw, ValidateOptions{})
			require.ErrorIs(t, err, ErrInsecureTLS)
			require.ErrorIs(t, err, ErrInvalidConfig)
		})
	}

	t.Run("query_invalid_bool_rejected", func(t *testing.T) {
		t.Parallel()
		_, err := ParseAndValidate(fmt.Sprintf("vless://%s@203.0.113.10:443?security=tls&sni=example.com&skip-cert-verify=maybe", testUUID), ValidateOptions{})
		require.ErrorIs(t, err, ErrInvalidConfig)
		require.NotErrorIs(t, err, ErrInsecureTLS)
	})
}
