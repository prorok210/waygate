package xray_test

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/prorok210/waygate/internal/driver/xray"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

func genValidWGKey(t *testing.T) string {
	t.Helper()
	var b [32]byte
	_, err := rand.Read(b[:])
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(b[:])
}

func TestInjectOutboundDialerProxy_AllProtocolsAndPreservation(t *testing.T) {
	t.Parallel()

	const testUUID = "11111111-2222-4333-8444-555555555555"
	realityPub := genRealityKey(t)
	wgPriv := genValidWGKey(t)
	wgPub := genValidWGKey(t)

	vmessJSON, err := json.Marshal(map[string]any{
		"v": "2", "add": "198.51.100.20", "port": 443, "id": testUUID,
		"aid": 0, "scy": "auto", "net": "ws", "host": "ws.example.com",
		"path": "/ws", "tls": "tls", "sni": "ws.example.com", "fp": "chrome",
	})
	require.NoError(t, err)

	uris := []struct {
		name         string
		rawURI       string
		wantProtocol string
		extraCheck   func(t *testing.T, obj map[string]any)
	}{
		{
			name:         "socks_without_streamSettings",
			rawURI:       "socks5://alice:pass@203.0.113.50:1080",
			wantProtocol: "socks",
		},
		{
			name:         "shadowsocks_without_streamSettings",
			rawURI:       "ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:ss-pass")) + "@203.0.113.40:8388",
			wantProtocol: "shadowsocks",
		},
		{
			name:         "http_plain_without_streamSettings",
			rawURI:       "http://bob:pass@203.0.113.60:8080",
			wantProtocol: "http",
		},
		{
			name:         "wireguard_without_streamSettings_preserves_noKernelTun",
			rawURI:       fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.2/32\n\n[Peer]\nPublicKey = %s\nEndpoint = 203.0.113.70:51820\n", wgPriv, wgPub),
			wantProtocol: "wireguard",
			extraCheck: func(t *testing.T, obj map[string]any) {
				settings := requireMap(t, obj["settings"])
				noKernel, ok := settings["noKernelTun"].(bool)
				require.True(t, ok)
				assert.True(t, noKernel)
			},
		},
		{
			name:         "vless_reality_xhttp_preserves_streamSettings",
			rawURI:       fmt.Sprintf("vless://%s@203.0.113.10:443?security=reality&sni=cdn.example.com&fp=chrome&pbk=%s&sid=01ab&type=xhttp&path=%%2Fxhttp&mode=stream-one", testUUID, realityPub),
			wantProtocol: "vless",
			extraCheck: func(t *testing.T, obj map[string]any) {
				ss := requireMap(t, obj["streamSettings"])
				assert.Equal(t, "xhttp", ss["network"])
				assert.Equal(t, "reality", ss["security"])
				rs := requireMap(t, ss["realitySettings"])
				assert.Equal(t, "cdn.example.com", rs["serverName"])
				xs := requireMap(t, ss["xhttpSettings"])
				assert.Equal(t, "/xhttp", xs["path"])
			},
		},
		{
			name:         "vmess_ws_tls_preserves_streamSettings",
			rawURI:       "vmess://" + base64.StdEncoding.EncodeToString(vmessJSON),
			wantProtocol: "vmess",
			extraCheck: func(t *testing.T, obj map[string]any) {
				ss := requireMap(t, obj["streamSettings"])
				ws := requireMap(t, ss["wsSettings"])
				assert.Equal(t, "/ws", ws["path"])
			},
		},
		{
			name:         "trojan_grpc_tls_preserves_streamSettings",
			rawURI:       "trojan://tr-pass@192.0.2.15:443?security=tls&sni=tr.example.com&type=grpc&serviceName=trsvc",
			wantProtocol: "trojan",
			extraCheck: func(t *testing.T, obj map[string]any) {
				ss := requireMap(t, obj["streamSettings"])
				gs := requireMap(t, ss["grpcSettings"])
				assert.Equal(t, "trsvc", gs["serviceName"])
			},
		},
	}

	dialerRaw := json.RawMessage(`{"tag":"gw-c1-h1","protocol":"socks","settings":{"servers":[{"address":"203.0.113.51","port":1080}]}}`)

	for _, tc := range uris {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			parsed, err := upstream.ParseAndValidate(tc.rawURI, upstream.ValidateOptions{})
			require.NoError(t, err)
			built, err := parsed.BuildXrayOutbound("gw-c1-h2")
			require.NoError(t, err)

			injected, err := xray.InjectOutboundDialerProxy(built, "gw-c1-h1")
			require.NoError(t, err)

			var obj map[string]any
			require.NoError(t, json.Unmarshal(injected, &obj))
			assert.Equal(t, tc.wantProtocol, obj["protocol"])
			assert.Equal(t, "gw-c1-h2", obj["tag"])
			ss := requireMap(t, obj["streamSettings"])
			so := requireMap(t, ss["sockopt"])
			assert.Equal(t, "gw-c1-h1", so["dialerProxy"])
			if tc.extraCheck != nil {
				tc.extraCheck(t, obj)
			}

			require.NoError(t, topology.ValidateDialerProxyGraph([]json.RawMessage{dialerRaw, injected}))
		})
	}

	t.Run("preserves existing sockopt fields", func(t *testing.T) {
		raw := json.RawMessage(`{"tag":"gw-2","protocol":"vless","streamSettings":{"network":"tcp","security":"tls","tlsSettings":{"serverName":"cdn.example.com"},"sockopt":{"mark":255,"tcpFastOpen":true}}}`)
		injected, err := xray.InjectOutboundDialerProxy(raw, "gw-1")
		require.NoError(t, err)

		var obj map[string]any
		require.NoError(t, json.Unmarshal(injected, &obj))
		ss := requireMap(t, obj["streamSettings"])
		assert.Equal(t, "cdn.example.com", requireMap(t, ss["tlsSettings"])["serverName"])
		so := requireMap(t, ss["sockopt"])
		assert.Equal(t, "gw-1", so["dialerProxy"])
		assert.InDelta(t, float64(255), so["mark"], 0)
		assert.Equal(t, true, so["tcpFastOpen"])
	})
}

func TestInjectOutboundDialerProxy_RejectsInvalidInputs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		raw       string
		dialerTag string
	}{
		{"empty_dialer_tag", `{"tag":"a","protocol":"socks"}`, ""},
		{"whitespace_dialer_tag", `{"tag":"a","protocol":"socks"}`, " gw-1 "},
		{"control_char_dialer_tag", `{"tag":"a","protocol":"socks"}`, "gw-1\n"},
		{"self_reference_dialer_tag", `{"tag":"gw-1","protocol":"socks"}`, "gw-1"},
		{"empty_json", ``, "gw-1"},
		{"null_json", `null`, "gw-1"},
		{"array_json", `[]`, "gw-1"},
		{"malformed_json", `{bad`, "gw-1"},
		{"trailing_tokens", `{"protocol":"socks"}{"extra":1}`, "gw-1"},
		{"missing_protocol", `{"tag":"gw-2"}`, "gw-1"},
		{"non_object_streamSettings", `{"protocol":"socks","streamSettings":"bad"}`, "gw-1"},
		{"non_object_sockopt", `{"protocol":"socks","streamSettings":{"sockopt":[]}}`, "gw-1"},
		{"non_canonical_StreamSettings", `{"protocol":"socks","StreamSettings":{}}`, "gw-1"},
		{"non_canonical_Sockopt", `{"protocol":"socks","streamSettings":{"Sockopt":{}}}`, "gw-1"},
		{"existing_dialerProxy", `{"protocol":"socks","streamSettings":{"sockopt":{"dialerProxy":"other"}}}`, "gw-1"},
		{"existing_DialerProxy_case_variant", `{"protocol":"socks","streamSettings":{"sockopt":{"DialerProxy":"other"}}}`, "gw-1"},
		{"existing_proxySettings", `{"protocol":"socks","proxySettings":{"tag":"other"}}`, "gw-1"},
		{"array_nested_ProxySettings", `{"protocol":"socks","settings":{"servers":[{"ProxySettings":{"tag":"other"}}]}}`, "gw-1"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := xray.InjectOutboundDialerProxy(json.RawMessage(tc.raw), tc.dialerTag)
			require.Error(t, err)
		})
	}
}

func TestValidateDialerProxyGraph(t *testing.T) {
	t.Parallel()

	validCases := []struct {
		name      string
		outbounds []string
	}{
		{"empty_slice", nil},
		{"no_streamSettings", []string{`{"tag":"a","protocol":"socks"}`}},
		{"streamSettings_without_sockopt", []string{`{"tag":"a","protocol":"vless","streamSettings":{"network":"tcp"}}`}},
		{"sockopt_without_dialerProxy", []string{`{"tag":"a","protocol":"vless","streamSettings":{"sockopt":{"mark":1}}}`}},
		{"freedom_sockopt_domainStrategy", []string{`{"tag":"egress-c1","protocol":"freedom","settings":{},"streamSettings":{"sockopt":{"domainStrategy":"UseIP"}}}`}},
		{"explicit_empty_dialerProxy", []string{`{"tag":"a","protocol":"socks","streamSettings":{"sockopt":{"dialerProxy":""}}}`}},
		{
			name: "linear_chain_A_B_C",
			outbounds: []string{
				`{"tag":"c","protocol":"socks"}`,
				`{"tag":"b","protocol":"socks","streamSettings":{"sockopt":{"dialerProxy":"c"}}}`,
				`{"tag":"a","protocol":"vless","streamSettings":{"sockopt":{"dialerProxy":"b"}}}`,
			},
		},
		{
			name: "fan_in_DAG_A_to_C_and_B_to_C",
			outbounds: []string{
				`{"tag":"a","protocol":"socks","streamSettings":{"sockopt":{"dialerProxy":"c"}}}`,
				`{"tag":"b","protocol":"socks","streamSettings":{"sockopt":{"dialerProxy":"c"}}}`,
				`{"tag":"c","protocol":"freedom"}`,
			},
		},
	}

	for _, tc := range validCases {
		t.Run("valid_"+tc.name, func(t *testing.T) {
			t.Parallel()
			raws := make([]json.RawMessage, len(tc.outbounds))
			for i, s := range tc.outbounds {
				raws[i] = json.RawMessage(s)
			}
			require.NoError(t, topology.ValidateDialerProxyGraph(raws))
		})
	}

	invalidCases := []struct {
		name      string
		outbounds []string
	}{
		{"empty_json", []string{``}},
		{"null_json", []string{`null`}},
		{"trailing_tokens", []string{`{"tag":"a"}{}`}},
		{"missing_tag", []string{`{"protocol":"socks"}`}},
		{"empty_tag", []string{`{"tag":"  ","protocol":"socks"}`}},
		{"control_char_tag", []string{"{\"tag\":\"a\\nb\"}"}},
		{"duplicate_tag", []string{`{"tag":"a"}`, `{"tag":"a"}`}},
		{"duplicate_case_variant_tag", []string{`{"tag":"a","Tag":"b"}`}},
		{"non_object_streamSettings", []string{`{"tag":"a","streamSettings":123}`}},
		{"non_object_sockopt", []string{`{"tag":"a","streamSettings":{"sockopt":"bad"}}`}},
		{"non_string_dialerProxy_int", []string{`{"tag":"a","streamSettings":{"sockopt":{"dialerProxy":123}}}`}},
		{"non_string_dialerProxy_null", []string{`{"tag":"a","streamSettings":{"sockopt":{"dialerProxy":null}}}`}},
		{"non_string_dialerProxy_bool", []string{`{"tag":"a","streamSettings":{"sockopt":{"dialerProxy":true}}}`}},
		{"whitespace_dialerProxy", []string{`{"tag":"a"}`, `{"tag":"b","streamSettings":{"sockopt":{"dialerProxy":" a"}}}`}},
		{"duplicate_case_variant_dialerProxy", []string{`{"tag":"a"}`, `{"tag":"b","streamSettings":{"sockopt":{"dialerProxy":"a","DialerProxy":"a"}}}`}},
		{"missing_target_tag", []string{`{"tag":"a","streamSettings":{"sockopt":{"dialerProxy":"missing"}}}`}},
		{"case_variant_missing_target", []string{`{"tag":"a","StreamSettings":{"Sockopt":{"DialerProxy":"missing"}}}`}},
		{"self_loop", []string{`{"tag":"a","streamSettings":{"sockopt":{"dialerProxy":"a"}}}`}},
		{
			name: "two_node_cycle",
			outbounds: []string{
				`{"tag":"a","streamSettings":{"sockopt":{"dialerProxy":"b"}}}`,
				`{"tag":"b","streamSettings":{"sockopt":{"dialerProxy":"a"}}}`,
			},
		},
		{
			name: "three_node_cycle",
			outbounds: []string{
				`{"tag":"a","streamSettings":{"sockopt":{"dialerProxy":"b"}}}`,
				`{"tag":"b","streamSettings":{"sockopt":{"dialerProxy":"c"}}}`,
				`{"tag":"c","streamSettings":{"sockopt":{"dialerProxy":"a"}}}`,
			},
		},
		{
			name: "tail_into_cycle",
			outbounds: []string{
				`{"tag":"x","streamSettings":{"sockopt":{"dialerProxy":"a"}}}`,
				`{"tag":"a","streamSettings":{"sockopt":{"dialerProxy":"b"}}}`,
				`{"tag":"b","streamSettings":{"sockopt":{"dialerProxy":"a"}}}`,
			},
		},
	}

	for _, tc := range invalidCases {
		t.Run("invalid_"+tc.name, func(t *testing.T) {
			t.Parallel()
			raws := make([]json.RawMessage, len(tc.outbounds))
			for i, s := range tc.outbounds {
				raws[i] = json.RawMessage(s)
			}
			require.Error(t, topology.ValidateDialerProxyGraph(raws))
		})
	}
}
