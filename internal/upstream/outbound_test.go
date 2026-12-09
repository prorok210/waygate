package upstream

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func requireJSONMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	require.True(t, ok, "expected map[string]any, got %T", v)
	return m
}

func requireJSONSlice(t *testing.T, v any) []any {
	t.Helper()
	s, ok := v.([]any)
	require.True(t, ok, "expected []any, got %T", v)
	return s
}

func requireJSONInt(t *testing.T, v any) int {
	t.Helper()
	f, ok := v.(float64)
	require.True(t, ok, "expected float64 JSON number, got %T", v)
	return int(f)
}

func TestBuildXrayOutbound_AllProtocolsAndDeterminism(t *testing.T) {
	t.Parallel()

	const testUUID = "11111111-2222-4333-8444-555555555555"
	realityPub := generateTestRealityPubKey(t)
	wgPriv := generateTestWGKey(t)
	wgPub := generateTestWGKey(t)
	wgPSK := generateTestWGKey(t)

	vmessJSON, err := json.Marshal(map[string]any{
		"v": "2", "add": "198.51.100.20", "port": 443, "id": testUUID,
		"aid": 0, "scy": "auto", "net": "ws", "host": "ws.example.com",
		"path": "/ws", "tls": "tls", "sni": "ws.example.com", "fp": "chrome",
	})
	require.NoError(t, err)

	cases := []struct {
		name         string
		raw          string
		tag          string
		wantProtocol string
		check        func(t *testing.T, obj map[string]any)
	}{
		{
			name:         "vless_reality_xhttp",
			raw:          fmt.Sprintf("vless://%s@203.0.113.10:443?security=reality&sni=cdn.example.com&fp=chrome&pbk=%s&sid=01ab&spx=%%2F&type=xhttp&path=%%2Fxhttp&host=cdn.example.com&mode=stream-one", testUUID, realityPub),
			tag:          "egress-1",
			wantProtocol: "vless",
			check: func(t *testing.T, obj map[string]any) {
				stream := requireJSONMap(t, obj["streamSettings"])
				assert.Equal(t, "xhttp", stream["network"])
				assert.Equal(t, "reality", stream["security"])
				rs := requireJSONMap(t, stream["realitySettings"])
				assert.Equal(t, "cdn.example.com", rs["serverName"])
				assert.Equal(t, realityPub, rs["publicKey"])
				assert.Equal(t, "01ab", rs["shortId"])
				xs := requireJSONMap(t, stream["xhttpSettings"])
				assert.Equal(t, "/xhttp", xs["path"])
				assert.Equal(t, "stream-one", xs["mode"])
			},
		},
		{
			name:         "vmess_ws_tls",
			raw:          "vmess://" + base64.StdEncoding.EncodeToString(vmessJSON),
			tag:          "egress-2",
			wantProtocol: "vmess",
			check: func(t *testing.T, obj map[string]any) {
				settings := requireJSONMap(t, obj["settings"])
				vnextSlice := requireJSONSlice(t, settings["vnext"])
				require.NotEmpty(t, vnextSlice)
				vnext := requireJSONMap(t, vnextSlice[0])
				assert.Equal(t, "198.51.100.20", vnext["address"])
				assert.Equal(t, 443, requireJSONInt(t, vnext["port"]))
				stream := requireJSONMap(t, obj["streamSettings"])
				ws := requireJSONMap(t, stream["wsSettings"])
				assert.Equal(t, "/ws", ws["path"])
				assert.Equal(t, "ws.example.com", ws["host"])
			},
		},
		{
			name:         "trojan_grpc_tls",
			raw:          "trojan://tr-pass-test@192.0.2.15:443?security=tls&sni=tr.example.com&type=grpc&serviceName=trsvc",
			tag:          "egress-3",
			wantProtocol: "trojan",
			check: func(t *testing.T, obj map[string]any) {
				settings := requireJSONMap(t, obj["settings"])
				servers := requireJSONSlice(t, settings["servers"])
				require.NotEmpty(t, servers)
				srv := requireJSONMap(t, servers[0])
				assert.Equal(t, "192.0.2.15", srv["address"])
				assert.Equal(t, "tr-pass-test", srv["password"])
				stream := requireJSONMap(t, obj["streamSettings"])
				gs := requireJSONMap(t, stream["grpcSettings"])
				assert.Equal(t, "trsvc", gs["serviceName"])
			},
		},
		{
			name:         "shadowsocks",
			raw:          "ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:ss-pass-test")) + "@203.0.113.40:8388",
			tag:          "egress-4",
			wantProtocol: "shadowsocks",
			check: func(t *testing.T, obj map[string]any) {
				settings := requireJSONMap(t, obj["settings"])
				servers := requireJSONSlice(t, settings["servers"])
				require.NotEmpty(t, servers)
				srv := requireJSONMap(t, servers[0])
				assert.Equal(t, "aes-256-gcm", srv["method"])
				assert.Equal(t, "ss-pass-test", srv["password"])
			},
		},
		{
			name:         "socks",
			raw:          "socks5://alice:socks-pass@203.0.113.50:1080",
			tag:          "egress-5",
			wantProtocol: "socks",
			check: func(t *testing.T, obj map[string]any) {
				settings := requireJSONMap(t, obj["settings"])
				servers := requireJSONSlice(t, settings["servers"])
				require.NotEmpty(t, servers)
				srv := requireJSONMap(t, servers[0])
				users := requireJSONSlice(t, srv["users"])
				require.NotEmpty(t, users)
				u := requireJSONMap(t, users[0])
				assert.Equal(t, "alice", u["user"])
				assert.Equal(t, "socks-pass", u["pass"])
			},
		},
		{
			name:         "socks5h",
			raw:          "socks5h://alice:socks-pass@proxy.example.com:1080",
			tag:          "egress-5h",
			wantProtocol: "socks",
			check: func(t *testing.T, obj map[string]any) {
				settings := requireJSONMap(t, obj["settings"])
				servers := requireJSONSlice(t, settings["servers"])
				require.NotEmpty(t, servers)
				srv := requireJSONMap(t, servers[0])
				assert.Equal(t, "proxy.example.com", srv["address"])
				assert.InDelta(t, float64(1080), srv["port"], 0)
				users := requireJSONSlice(t, srv["users"])
				require.NotEmpty(t, users)
				u := requireJSONMap(t, users[0])
				assert.Equal(t, "alice", u["user"])
				assert.Equal(t, "socks-pass", u["pass"])
			},
		},
		{
			name:         "https_proxy",
			raw:          "https://bob:http-pass@proxy.example.com:8443?sni=proxy.example.com",
			tag:          "egress-6",
			wantProtocol: "http",
			check: func(t *testing.T, obj map[string]any) {
				stream := requireJSONMap(t, obj["streamSettings"])
				assert.Equal(t, "tls", stream["security"])
			},
		},
		{
			name:         "http_plain_proxy",
			raw:          "http://bob:http-pass@203.0.113.60:8080",
			tag:          "egress-6b",
			wantProtocol: "http",
			check: func(t *testing.T, obj map[string]any) {
				assert.NotContains(t, obj, "streamSettings")
			},
		},
		{
			name: "wireguard_ipv6",
			raw: fmt.Sprintf(
				"[Interface]\nPrivateKey = %s\nAddress = 10.250.0.2/32, fd00:db8::2/128\nMTU = 1380\nReserved = 1, 2, 3\n\n[Peer]\nPublicKey = %s\nPresharedKey = %s\nEndpoint = [2001:db8::70]:51820\nAllowedIPs = 0.0.0.0/0, ::/0\n",
				wgPriv, wgPub, wgPSK,
			),
			tag:          "egress-7",
			wantProtocol: "wireguard",
			check: func(t *testing.T, obj map[string]any) {
				settings := requireJSONMap(t, obj["settings"])
				assert.Equal(t, wgPriv, settings["secretKey"])
				assert.Equal(t, 1380, requireJSONInt(t, settings["mtu"]))
				noKernelTun, ok := settings["noKernelTun"].(bool)
				require.True(t, ok)
				assert.True(t, noKernelTun)
				peers := requireJSONSlice(t, settings["peers"])
				require.NotEmpty(t, peers)
				peer := requireJSONMap(t, peers[0])
				assert.Equal(t, wgPub, peer["publicKey"])
				assert.Equal(t, wgPSK, peer["preSharedKey"])
				assert.Equal(t, "[2001:db8::70]:51820", peer["endpoint"])
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			parsed, err := ParseAndValidate(tc.raw, ValidateOptions{})
			require.NoError(t, err)

			out1, err := parsed.BuildXrayOutbound(tc.tag)
			require.NoError(t, err)
			out2, err := parsed.BuildXrayOutbound(tc.tag)
			require.NoError(t, err)
			assert.Equal(t, out1, out2, "outbound JSON must be deterministic")

			// Verify reconstructing via NormalizedConfig produces identical outbound bytes.
			rebuilt := &ParsedUpstream{NormalizedConfig: parsed.NormalizedConfig}
			out3, err := rebuilt.BuildXrayOutbound(tc.tag)
			require.NoError(t, err)
			assert.Equal(t, out1, out3, "outbound JSON from NormalizedConfig must match")

			// Ensure no proxySettings or dialerProxy ever appears in output.
			lower := strings.ToLower(string(out1))
			assert.NotContains(t, lower, "proxysettings")
			assert.NotContains(t, lower, "dialerproxy")

			var obj map[string]any
			require.NoError(t, json.Unmarshal(out1, &obj))
			assert.Equal(t, tc.tag, obj["tag"])
			assert.Equal(t, tc.wantProtocol, obj["protocol"])
			tc.check(t, obj)
		})
	}
}

func TestBuildXrayOutbound_RejectsInvalidTags(t *testing.T) {
	t.Parallel()

	parsed, err := ParseAndValidate("socks5://203.0.113.10:1080", ValidateOptions{})
	require.NoError(t, err)

	for _, badTag := range []string{"", " ", "-leading-dash", "egress 1", "egress/1", strings.Repeat("a", MaxTagLen+1)} {
		_, err := parsed.BuildXrayOutbound(badTag)
		require.ErrorIs(t, err, ErrInvalidTag, "badTag=%q", badTag)
	}
}

func TestBuildXrayOutbound_VLESSXHTTPExtraAndWireGuardNoKernelTun(t *testing.T) {
	t.Parallel()

	const testUUID = "11111111-2222-4333-8444-555555555555"
	realityPub := generateTestRealityPubKey(t)

	t.Run("vless_xhttp_extra_xPaddingBytes", func(t *testing.T) {
		t.Parallel()
		raw := fmt.Sprintf(
			"vless://%s@203.0.113.10:443?encryption=none&security=reality&sni=cdn.example.com&fp=chrome&pbk=%s&sid=01ab&type=xhttp&mode=stream-one&path=%%2Fxhttp&extra=%%7B%%22xPaddingBytes%%22%%3A%%22100-1000%%22%%7D#WaygateLink",
			testUUID, realityPub,
		)
		parsed, err := ParseAndValidate(raw, ValidateOptions{})
		require.NoError(t, err)

		out, err := parsed.BuildXrayOutbound("egress-1")
		require.NoError(t, err)

		// Rebuilding via NormalizedConfig must produce identical deterministic bytes.
		rebuilt, err := (&ParsedUpstream{NormalizedConfig: parsed.NormalizedConfig}).BuildXrayOutbound("egress-1")
		require.NoError(t, err)
		assert.Equal(t, out, rebuilt)

		var obj map[string]any
		require.NoError(t, json.Unmarshal(out, &obj))
		stream := requireJSONMap(t, obj["streamSettings"])
		xs := requireJSONMap(t, stream["xhttpSettings"])
		assert.Equal(t, "/xhttp", xs["path"])
		assert.Equal(t, "stream-one", xs["mode"])
		assert.Equal(t, "100-1000", xs["xPaddingBytes"])
	})

	t.Run("vless_xhttp_extra_all_safe_fields", func(t *testing.T) {
		t.Parallel()
		raw := fmt.Sprintf(
			"vless://%s@203.0.113.11:443?security=reality&sni=cdn.example.com&fp=chrome&pbk=%s&type=xhttp&path=%%2Fapi&extra=%%7B%%22xPaddingBytes%%22%%3A%%22100-1000%%22%%2C%%22scMaxEachPostBytes%%22%%3A1000000%%2C%%22scMinPostsIntervalMs%%22%%3A%%2210-50%%22%%2C%%22scMaxBufferedPosts%%22%%3A30%%2C%%22noGRPCHeader%%22%%3Atrue%%2C%%22noSSEHeader%%22%%3Atrue%%2C%%22xmux%%22%%3A%%7B%%22maxConcurrency%%22%%3A%%2216-32%%22%%2C%%22maxConnections%%22%%3A0%%2C%%22cMaxReuseTimes%%22%%3A%%2264-128%%22%%2C%%22hMaxRequestTimes%%22%%3A%%22600-900%%22%%2C%%22hMaxReusableSecs%%22%%3A%%221800-3000%%22%%2C%%22hKeepAlivePeriod%%22%%3A60%%7D%%7D",
			testUUID, realityPub,
		)
		parsed, err := ParseAndValidate(raw, ValidateOptions{})
		require.NoError(t, err)
		out, err := parsed.BuildXrayOutbound("egress-2")
		require.NoError(t, err)
		var obj map[string]any
		require.NoError(t, json.Unmarshal(out, &obj))
		xs := requireJSONMap(t, requireJSONMap(t, obj["streamSettings"])["xhttpSettings"])
		assert.Equal(t, "100-1000", xs["xPaddingBytes"])
		assert.Equal(t, "1000000", xs["scMaxEachPostBytes"])
		assert.Equal(t, "10-50", xs["scMinPostsIntervalMs"])
		assert.Equal(t, 30, requireJSONInt(t, xs["scMaxBufferedPosts"]))
		assert.Equal(t, true, xs["noGRPCHeader"])
		assert.Equal(t, true, xs["noSSEHeader"])

		xmux := requireJSONMap(t, xs["xmux"])
		assert.Equal(t, "16-32", xmux["maxConcurrency"])
		assert.Equal(t, "0", xmux["maxConnections"])
		assert.Equal(t, "64-128", xmux["cMaxReuseTimes"])
		assert.Equal(t, "600-900", xmux["hMaxRequestTimes"])
		assert.Equal(t, "1800-3000", xmux["hMaxReusableSecs"])
		assert.Equal(t, 60, requireJSONInt(t, xmux["hKeepAlivePeriod"]))
	})

	t.Run("wireguard_always_sets_noKernelTun_true", func(t *testing.T) {
		t.Parallel()
		wgPriv := generateTestWGKey(t)
		wgPub := generateTestWGKey(t)
		raw := fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.2/32\n\n[Peer]\nPublicKey = %s\nEndpoint = 203.0.113.71:51820\n", wgPriv, wgPub)
		parsed, err := ParseAndValidate(raw, ValidateOptions{})
		require.NoError(t, err)
		out, err := parsed.BuildXrayOutbound("egress-wg")
		require.NoError(t, err)
		var obj map[string]any
		require.NoError(t, json.Unmarshal(out, &obj))
		settings := requireJSONMap(t, obj["settings"])
		noKernelTun, ok := settings["noKernelTun"].(bool)
		require.True(t, ok)
		assert.True(t, noKernelTun)
	})
}
