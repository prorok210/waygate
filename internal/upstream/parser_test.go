package upstream

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func generateTestKey32(t *testing.T) []byte {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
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
	if err != nil {
		t.Fatalf("marshal summary: %v", err)
	}
	summaryStr := string(summaryBytes)
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		if strings.Contains(summaryStr, secret) {
			t.Fatalf("secret leaked into Summary JSON: summary=%s", summaryStr)
		}
		if strings.Contains(parsed.Name, secret) {
			t.Fatalf("secret leaked into ParsedUpstream.Name: name=%s", parsed.Name)
		}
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
		if err != nil {
			t.Fatalf("ParseAndValidate vless failed: %v", err)
		}
		if parsed.Protocol != ProtocolVLESS {
			t.Fatalf("protocol=%q, want %q", parsed.Protocol, ProtocolVLESS)
		}
		if parsed.Name != "Exit Node 1" {
			t.Fatalf("name=%q, want %q", parsed.Name, "Exit Node 1")
		}
		wantSummary := Summary{
			Protocol:  ProtocolVLESS,
			Host:      "203.0.113.10",
			Port:      443,
			Transport: "xhttp",
			Security:  "reality",
			SNI:       "cdn.example.com",
		}
		if parsed.Summary != wantSummary {
			t.Fatalf("summary=%+v, want %+v", parsed.Summary, wantSummary)
		}
		assertNoSecretLeak(t, parsed, testUUID, realityPub)

		// Round-trip via ParseNormalized
		reparsed, err := ParseNormalized(parsed.NormalizedConfig, ValidateOptions{})
		if err != nil {
			t.Fatalf("ParseNormalized failed: %v", err)
		}
		if reparsed.NormalizedConfig != parsed.NormalizedConfig {
			t.Fatalf("normalized config not canonical across round-trip")
		}
	})

	t.Run("vless_tls_vision_tcp", func(t *testing.T) {
		t.Parallel()
		raw := fmt.Sprintf(
			"vless://%s@exit.example.com:443?security=tls&sni=exit.example.com&fp=firefox&flow=xtls-rprx-vision&type=tcp",
			testUUID,
		)
		parsed, err := ParseAndValidate(raw, ValidateOptions{})
		if err != nil {
			t.Fatalf("ParseAndValidate failed: %v", err)
		}
		if parsed.Summary.Security != "tls" || parsed.Summary.Transport != "tcp" || parsed.Summary.SNI != "exit.example.com" {
			t.Fatalf("unexpected summary: %+v", parsed.Summary)
		}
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
		rawJSON, _ := json.Marshal(payload)
		raw := "vmess://" + base64.StdEncoding.EncodeToString(rawJSON)
		parsed, err := ParseAndValidate(raw, ValidateOptions{})
		if err != nil {
			t.Fatalf("ParseAndValidate vmess failed: %v", err)
		}
		if parsed.Protocol != ProtocolVMess || parsed.Name != "VMess Test Node" {
			t.Fatalf("unexpected parsed vmess: protocol=%q name=%q", parsed.Protocol, parsed.Name)
		}
		if parsed.Summary.Host != "198.51.100.20" || parsed.Summary.Port != 443 ||
			parsed.Summary.Transport != "ws" || parsed.Summary.Security != "tls" || parsed.Summary.SNI != "ws.example.com" {
			t.Fatalf("unexpected vmess summary: %+v", parsed.Summary)
		}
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
		rawJSON, _ := json.Marshal(payload)
		raw := "vmess://" + base64.RawURLEncoding.EncodeToString(rawJSON)
		parsed, err := ParseAndValidate(raw, ValidateOptions{})
		if err != nil {
			t.Fatalf("ParseAndValidate vmess grpc failed: %v", err)
		}
		if parsed.Summary.Host != "2001:db8::20" || parsed.Summary.Port != 8443 || parsed.Summary.Transport != "grpc" {
			t.Fatalf("unexpected vmess grpc summary: %+v", parsed.Summary)
		}
		assertNoSecretLeak(t, parsed, testUUID)
	})

	t.Run("trojan_tls_grpc", func(t *testing.T) {
		t.Parallel()
		secret := "trojan-secret-pass-99"
		raw := fmt.Sprintf("trojan://%s@192.0.2.15:443?security=tls&sni=tr.example.com&fp=safari&type=grpc&serviceName=trsvc#Trojan1", secret)
		parsed, err := ParseAndValidate(raw, ValidateOptions{})
		if err != nil {
			t.Fatalf("ParseAndValidate trojan failed: %v", err)
		}
		if parsed.Protocol != ProtocolTrojan || parsed.Name != "Trojan1" {
			t.Fatalf("unexpected trojan parsed: %+v", parsed)
		}
		if parsed.Summary.Security != "tls" || parsed.Summary.Transport != "grpc" || parsed.Summary.SNI != "tr.example.com" {
			t.Fatalf("unexpected trojan summary: %+v", parsed.Summary)
		}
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
			if err != nil {
				t.Fatalf("cipher %s failed: %v", cipher, err)
			}
			if parsed.Protocol != ProtocolShadowsocks || parsed.Summary.Security != cipher {
				t.Fatalf("unexpected ss parsed for %s: %+v", cipher, parsed.Summary)
			}
			if parsed.Name != "SS+"+cipher {
				t.Fatalf("fragment '+' should be preserved: got %q", parsed.Name)
			}
			assertNoSecretLeak(t, parsed, pass, userinfo)
		}
	})

	t.Run("shadowsocks_legacy_ipv4_and_ipv6", func(t *testing.T) {
		t.Parallel()
		pass := "legacy@pass:word"
		legacyV4 := "ss://" + base64.StdEncoding.EncodeToString([]byte("chacha20-ietf-poly1305:"+pass+"@198.51.100.41:8388")) + "#LegacyV4"
		parsed, err := ParseAndValidate(legacyV4, ValidateOptions{})
		if err != nil {
			t.Fatalf("legacy ss ipv4 failed: %v", err)
		}
		if parsed.Summary.Host != "198.51.100.41" || parsed.Summary.Port != 8388 || parsed.Summary.Security != "chacha20-ietf-poly1305" {
			t.Fatalf("unexpected legacy ss summary: %+v", parsed.Summary)
		}
		assertNoSecretLeak(t, parsed, pass)

		legacyV6 := "ss://" + base64.RawStdEncoding.EncodeToString([]byte("aes-256-gcm:"+pass+"@[2001:db8::41]:8388"))
		parsedV6, err := ParseAndValidate(legacyV6, ValidateOptions{})
		if err != nil {
			t.Fatalf("legacy ss ipv6 failed: %v", err)
		}
		if parsedV6.Summary.Host != "2001:db8::41" || parsedV6.Summary.Port != 8388 {
			t.Fatalf("unexpected legacy ss ipv6 summary: %+v", parsedV6.Summary)
		}
		assertNoSecretLeak(t, parsedV6, pass)
	})

	t.Run("socks5_and_socks", func(t *testing.T) {
		t.Parallel()
		pass := "socks-secret-pass"
		p1, err := ParseAndValidate("socks5://proxyuser:"+pass+"@203.0.113.50:1080#SocksAuth", ValidateOptions{})
		if err != nil {
			t.Fatalf("socks5 with auth failed: %v", err)
		}
		if p1.Protocol != ProtocolSOCKS || p1.Summary.Port != 1080 || p1.Summary.Security != "none" {
			t.Fatalf("unexpected socks5 summary: %+v", p1.Summary)
		}
		assertNoSecretLeak(t, p1, "proxyuser", pass)

		p2, err := ParseAndValidate("socks://192.0.2.50:1080", ValidateOptions{})
		if err != nil {
			t.Fatalf("socks without auth failed: %v", err)
		}
		if p2.Protocol != ProtocolSOCKS || p2.Name != "socks-192.0.2.50:1080" {
			t.Fatalf("unexpected socks parsed: %+v", p2)
		}
	})

	t.Run("http_and_https", func(t *testing.T) {
		t.Parallel()
		pass := "http-secret-pass"
		pHTTP, err := ParseAndValidate("http://alice:"+pass+"@198.51.100.60:8080#HTTP1", ValidateOptions{})
		if err != nil {
			t.Fatalf("http proxy failed: %v", err)
		}
		if pHTTP.Protocol != ProtocolHTTP || pHTTP.Summary.Security != "none" {
			t.Fatalf("unexpected http summary: %+v", pHTTP.Summary)
		}
		assertNoSecretLeak(t, pHTTP, "alice", pass)

		pHTTPS, err := ParseAndValidate("https://proxy.example.com:8443?sni=proxy.example.com&fp=chrome#HTTPS1", ValidateOptions{})
		if err != nil {
			t.Fatalf("https proxy failed: %v", err)
		}
		if pHTTPS.Protocol != ProtocolHTTP || pHTTPS.Summary.Security != "tls" || pHTTPS.Summary.SNI != "proxy.example.com" {
			t.Fatalf("unexpected https summary: %+v", pHTTPS.Summary)
		}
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
		if err != nil {
			t.Fatalf("ParseAndValidate wireguard failed: %v", err)
		}
		if parsed.Protocol != ProtocolWireGuard {
			t.Fatalf("protocol=%q, want wireguard", parsed.Protocol)
		}
		wantSummary := Summary{
			Protocol:  ProtocolWireGuard,
			Host:      "203.0.113.70",
			Port:      51820,
			Transport: "udp",
			Security:  "wireguard",
		}
		if parsed.Summary != wantSummary {
			t.Fatalf("summary=%+v, want %+v", parsed.Summary, wantSummary)
		}
		assertNoSecretLeak(t, parsed, wgPriv, wgPub, wgPSK)
	})
}

func TestParseAndValidate_RejectNestedProxyChains(t *testing.T) {
	t.Parallel()

	const testUUID = "11111111-2222-4333-8444-555555555555"
	wgPriv := generateTestWGKey(t)
	wgPub := generateTestWGKey(t)

	vmessNested, _ := json.Marshal(map[string]any{
		"v": "2", "add": "203.0.113.10", "port": 443, "id": testUUID,
		"proxySettings": map[string]any{"tag": "hop-1"},
	})
	vmessDialer, _ := json.Marshal(map[string]any{
		"v": "2", "add": "203.0.113.10", "port": 443, "id": testUUID,
		"dialerProxy": "hop-1",
	})
	vmessRelay, _ := json.Marshal(map[string]any{
		"v": "2", "add": "203.0.113.10", "port": 443, "id": testUUID,
		"relay": "hop-1",
	})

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
			if !errors.Is(err, ErrNestedProxyChain) {
				t.Fatalf("expected ErrNestedProxyChain for %s, got %v", tc.name, err)
			}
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
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if !errors.Is(err, tc.wantIs) {
				t.Fatalf("case %s: got error %v, want %v", tc.name, err, tc.wantIs)
			}
			if strings.Contains(err.Error(), canarySecret) || strings.Contains(err.Error(), wgPriv) {
				t.Fatalf("case %s: secret leaked into error message: %s", tc.name, err.Error())
			}
		})
	}
}

func TestParseAndValidate_AdditionalEdgeCases(t *testing.T) {
	t.Parallel()

	const testUUID = "11111111-2222-4333-8444-555555555555"
	wgPriv := generateTestWGKey(t)
	wgPub := generateTestWGKey(t)

	// VLESS flow with non-tcp or security=none must fail.
	if _, err := ParseAndValidate("vless://"+testUUID+"@203.0.113.10:443?security=tls&sni=example.com&type=ws&flow=xtls-rprx-vision", ValidateOptions{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for flow+ws, got %v", err)
	}
	if _, err := ParseAndValidate("vless://"+testUUID+"@203.0.113.10:443?security=none&sni=example.com", ValidateOptions{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for security=none with sni, got %v", err)
	}
	// Duplicate query parameter must fail.
	if _, err := ParseAndValidate("vless://"+testUUID+"@203.0.113.10:443?security=tls&security=none", ValidateOptions{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for duplicate query param, got %v", err)
	}

	// SIP022 direct 2022-blake3-* format.
	rawSIP022 := "ss://2022-blake3-aes-256-gcm:test-psk-value@203.0.113.42:8388#SIP022"
	parsedSS, err := ParseAndValidate(rawSIP022, ValidateOptions{})
	if err != nil {
		t.Fatalf("SIP022 direct format failed: %v", err)
	}
	if parsedSS.Summary.Security != "2022-blake3-aes-256-gcm" {
		t.Fatalf("unexpected SIP022 summary: %+v", parsedSS.Summary)
	}
	assertNoSecretLeak(t, parsedSS, "test-psk-value")

	// WireGuard with base64 Reserved (3 bytes) and DNS + defaults for MTU/AllowedIPs.
	resB64 := base64.StdEncoding.EncodeToString([]byte{7, 8, 9})
	rawWG := fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.5/32\nDNS = 192.0.2.53\nReserved = %s\n\n[Peer]\nPublicKey = %s\nEndpoint = wg.example.com:51820\n", wgPriv, resB64, wgPub)
	parsedWG, err := ParseAndValidate(rawWG, ValidateOptions{})
	if err != nil {
		t.Fatalf("WG with base64 reserved failed: %v", err)
	}
	outWG, err := parsedWG.BuildXrayOutbound("egress-9")
	if err != nil {
		t.Fatalf("BuildXrayOutbound WG failed: %v", err)
	}
	if !strings.Contains(string(outWG), `"reserved":[7,8,9]`) || !strings.Contains(string(outWG), `"mtu":1420`) || !strings.Contains(string(outWG), `"noKernelTun":true`) {
		t.Fatalf("unexpected WG outbound JSON: %s", outWG)
	}

	// WireGuard bad MTU, duplicate section, and missing Peer.
	badWGMTU := fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.5/32\nMTU = 500\n\n[Peer]\nPublicKey = %s\nEndpoint = 203.0.113.10:51820\n", wgPriv, wgPub)
	if _, err := ParseAndValidate(badWGMTU, ValidateOptions{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for bad MTU, got %v", err)
	}
	dupPeer := fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.5/32\n\n[Peer]\nPublicKey = %s\nEndpoint = 203.0.113.10:51820\n\n[Peer]\nPublicKey = %s\nEndpoint = 203.0.113.11:51820\n", wgPriv, wgPub, generateTestWGKey(t))
	if _, err := ParseAndValidate(dupPeer, ValidateOptions{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for multi-peer WG, got %v", err)
	}

	// ParseNormalized rejects dual-protocol specs, unknown fields, and nested proxy fields.
	if _, err := ParseNormalized(`{"v":1,"protocol":"socks","host":"203.0.113.10","port":1080,"socks":{},"http":{}}`, ValidateOptions{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for dual-protocol normalized config, got %v", err)
	}
	if _, err := ParseNormalized(`{"v":1,"protocol":"socks","host":"203.0.113.10","port":1080,"socks":{},"unknownField":1}`, ValidateOptions{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for unknown normalized field, got %v", err)
	}
	if _, err := ParseNormalized(`{"v":1,"protocol":"socks","host":"203.0.113.10","port":1080,"socks":{},"dialerProxy":"hop1"}`, ValidateOptions{}); !errors.Is(err, ErrNestedProxyChain) {
		t.Fatalf("expected ErrNestedProxyChain for normalized dialerProxy, got %v", err)
	}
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
				if err != nil {
					t.Fatalf("ParseAndValidate(%s) failed: %v", tc.name, err)
				}
				reparsed, err := ParseNormalized(parsed.NormalizedConfig, ValidateOptions{})
				if err != nil {
					t.Fatalf("ParseNormalized(%s) failed: %v", tc.name, err)
				}
				if reparsed.NormalizedConfig != parsed.NormalizedConfig {
					t.Fatalf("normalized config mismatch after round-trip for %s", tc.name)
				}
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
				if !errors.Is(err, tc.wantIs) {
					t.Fatalf("case %s: got err=%v, want %v", tc.name, err, tc.wantIs)
				}
				if strings.Contains(err.Error(), canary) || strings.Contains(err.Error(), testUUID) {
					t.Fatalf("case %s: sensitive input leaked in error: %v", tc.name, err)
				}
			})
		}
	})

	t.Run("parse_normalized_revalidates_xhttp_extra", func(t *testing.T) {
		t.Parallel()
		// xhttp_extra on non-xhttp transport must fail closed.
		nonXHTTP := `{"v":1,"protocol":"vless","host":"203.0.113.10","port":443,"vless":{"uuid":"` + testUUID + `","stream":{"network":"tcp","security":"tls","sni":"cdn.example.com","xhttp_extra":{"x_padding_bytes":"100-1000"}}}}`
		if _, err := ParseNormalized(nonXHTTP, ValidateOptions{}); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("expected ErrInvalidConfig for xhttp_extra on tcp, got %v", err)
		}
		// Inverted x_padding_bytes in normalized JSON must fail closed.
		badRange := `{"v":1,"protocol":"vless","host":"203.0.113.10","port":443,"vless":{"uuid":"` + testUUID + `","stream":{"network":"xhttp","security":"tls","sni":"cdn.example.com","xhttp_extra":{"x_padding_bytes":"1000-100"}}}}`
		if _, err := ParseNormalized(badRange, ValidateOptions{}); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("expected ErrInvalidConfig for inverted normalized x_padding_bytes, got %v", err)
		}
	})
}
