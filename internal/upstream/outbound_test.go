package upstream

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestBuildXrayOutbound_AllProtocolsAndDeterminism(t *testing.T) {
	t.Parallel()

	const testUUID = "11111111-2222-4333-8444-555555555555"
	realityPub := generateTestRealityPubKey(t)
	wgPriv := generateTestWGKey(t)
	wgPub := generateTestWGKey(t)
	wgPSK := generateTestWGKey(t)

	vmessJSON, _ := json.Marshal(map[string]any{
		"v": "2", "add": "198.51.100.20", "port": 443, "id": testUUID,
		"aid": 0, "scy": "auto", "net": "ws", "host": "ws.example.com",
		"path": "/ws", "tls": "tls", "sni": "ws.example.com", "fp": "chrome",
	})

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
				stream := obj["streamSettings"].(map[string]any)
				if stream["network"] != "xhttp" || stream["security"] != "reality" {
					t.Fatalf("unexpected streamSettings: %#v", stream)
				}
				rs := stream["realitySettings"].(map[string]any)
				if rs["serverName"] != "cdn.example.com" || rs["publicKey"] != realityPub || rs["shortId"] != "01ab" {
					t.Fatalf("unexpected realitySettings: %#v", rs)
				}
				xs := stream["xhttpSettings"].(map[string]any)
				if xs["path"] != "/xhttp" || xs["mode"] != "stream-one" {
					t.Fatalf("unexpected xhttpSettings: %#v", xs)
				}
			},
		},
		{
			name:         "vmess_ws_tls",
			raw:          "vmess://" + base64.StdEncoding.EncodeToString(vmessJSON),
			tag:          "egress-2",
			wantProtocol: "vmess",
			check: func(t *testing.T, obj map[string]any) {
				settings := obj["settings"].(map[string]any)
				vnext := settings["vnext"].([]any)[0].(map[string]any)
				if vnext["address"] != "198.51.100.20" || int(vnext["port"].(float64)) != 443 {
					t.Fatalf("unexpected vmess vnext: %#v", vnext)
				}
				stream := obj["streamSettings"].(map[string]any)
				ws := stream["wsSettings"].(map[string]any)
				if ws["path"] != "/ws" || ws["host"] != "ws.example.com" {
					t.Fatalf("unexpected wsSettings: %#v", ws)
				}
			},
		},
		{
			name:         "trojan_grpc_tls",
			raw:          "trojan://tr-pass-test@192.0.2.15:443?security=tls&sni=tr.example.com&type=grpc&serviceName=trsvc",
			tag:          "egress-3",
			wantProtocol: "trojan",
			check: func(t *testing.T, obj map[string]any) {
				settings := obj["settings"].(map[string]any)
				srv := settings["servers"].([]any)[0].(map[string]any)
				if srv["address"] != "192.0.2.15" || srv["password"] != "tr-pass-test" {
					t.Fatalf("unexpected trojan server: %#v", srv)
				}
				stream := obj["streamSettings"].(map[string]any)
				gs := stream["grpcSettings"].(map[string]any)
				if gs["serviceName"] != "trsvc" {
					t.Fatalf("unexpected grpcSettings: %#v", gs)
				}
			},
		},
		{
			name:         "shadowsocks",
			raw:          "ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:ss-pass-test")) + "@203.0.113.40:8388",
			tag:          "egress-4",
			wantProtocol: "shadowsocks",
			check: func(t *testing.T, obj map[string]any) {
				settings := obj["settings"].(map[string]any)
				srv := settings["servers"].([]any)[0].(map[string]any)
				if srv["method"] != "aes-256-gcm" || srv["password"] != "ss-pass-test" {
					t.Fatalf("unexpected ss server: %#v", srv)
				}
			},
		},
		{
			name:         "socks",
			raw:          "socks5://alice:socks-pass@203.0.113.50:1080",
			tag:          "egress-5",
			wantProtocol: "socks",
			check: func(t *testing.T, obj map[string]any) {
				settings := obj["settings"].(map[string]any)
				srv := settings["servers"].([]any)[0].(map[string]any)
				users := srv["users"].([]any)
				u := users[0].(map[string]any)
				if u["user"] != "alice" || u["pass"] != "socks-pass" {
					t.Fatalf("unexpected socks user: %#v", u)
				}
			},
		},
		{
			name:         "https_proxy",
			raw:          "https://bob:http-pass@proxy.example.com:8443?sni=proxy.example.com",
			tag:          "egress-6",
			wantProtocol: "http",
			check: func(t *testing.T, obj map[string]any) {
				stream := obj["streamSettings"].(map[string]any)
				if stream["security"] != "tls" {
					t.Fatalf("expected tls streamSettings for https proxy: %#v", stream)
				}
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
				settings := obj["settings"].(map[string]any)
				if settings["secretKey"] != wgPriv || int(settings["mtu"].(float64)) != 1380 {
					t.Fatalf("unexpected wg settings: %#v", settings)
				}
				if noKernelTun, ok := settings["noKernelTun"].(bool); !ok || !noKernelTun {
					t.Fatalf("expected wireguard settings.noKernelTun=true, got %#v", settings["noKernelTun"])
				}
				peer := settings["peers"].([]any)[0].(map[string]any)
				if peer["publicKey"] != wgPub || peer["preSharedKey"] != wgPSK || peer["endpoint"] != "[2001:db8::70]:51820" {
					t.Fatalf("unexpected wg peer: %#v", peer)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			parsed, err := ParseAndValidate(tc.raw, ValidateOptions{})
			if err != nil {
				t.Fatalf("ParseAndValidate failed: %v", err)
			}

			out1, err := parsed.BuildXrayOutbound(tc.tag)
			if err != nil {
				t.Fatalf("BuildXrayOutbound #1 failed: %v", err)
			}
			out2, err := parsed.BuildXrayOutbound(tc.tag)
			if err != nil {
				t.Fatalf("BuildXrayOutbound #2 failed: %v", err)
			}
			if !bytes.Equal(out1, out2) {
				t.Fatalf("outbound JSON is not deterministic:\n1: %s\n2: %s", out1, out2)
			}

			// Verify reconstructing via NormalizedConfig produces identical outbound bytes.
			rebuilt := &ParsedUpstream{NormalizedConfig: parsed.NormalizedConfig}
			out3, err := rebuilt.BuildXrayOutbound(tc.tag)
			if err != nil {
				t.Fatalf("BuildXrayOutbound from NormalizedConfig failed: %v", err)
			}
			if !bytes.Equal(out1, out3) {
				t.Fatalf("outbound JSON from NormalizedConfig differs:\norig: %s\nrebuilt: %s", out1, out3)
			}

			// Ensure no proxySettings or dialerProxy ever appears in output.
			lower := strings.ToLower(string(out1))
			if strings.Contains(lower, "proxysettings") || strings.Contains(lower, "dialerproxy") {
				t.Fatalf("nested proxy field found in generated outbound: %s", out1)
			}

			var obj map[string]any
			if err := json.Unmarshal(out1, &obj); err != nil {
				t.Fatalf("unmarshal outbound JSON: %v", err)
			}
			if obj["tag"] != tc.tag {
				t.Fatalf("tag=%v, want %q", obj["tag"], tc.tag)
			}
			if obj["protocol"] != tc.wantProtocol {
				t.Fatalf("protocol=%v, want %q", obj["protocol"], tc.wantProtocol)
			}
			tc.check(t, obj)
		})
	}
}

func TestBuildXrayOutbound_RejectsInvalidTags(t *testing.T) {
	t.Parallel()

	parsed, err := ParseAndValidate("socks5://203.0.113.10:1080", ValidateOptions{})
	if err != nil {
		t.Fatalf("ParseAndValidate failed: %v", err)
	}

	for _, badTag := range []string{"", " ", "-leading-dash", "egress 1", "egress/1", strings.Repeat("a", MaxTagLen+1)} {
		if _, err := parsed.BuildXrayOutbound(badTag); !errors.Is(err, ErrInvalidTag) {
			t.Fatalf("expected ErrInvalidTag for %q, got %v", badTag, err)
		}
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
		if err != nil {
			t.Fatalf("ParseAndValidate failed: %v", err)
		}

		out, err := parsed.BuildXrayOutbound("egress-1")
		if err != nil {
			t.Fatalf("BuildXrayOutbound failed: %v", err)
		}

		// Rebuilding via NormalizedConfig must produce identical deterministic bytes.
		rebuilt, err := (&ParsedUpstream{NormalizedConfig: parsed.NormalizedConfig}).BuildXrayOutbound("egress-1")
		if err != nil {
			t.Fatalf("BuildXrayOutbound from NormalizedConfig failed: %v", err)
		}
		if !bytes.Equal(out, rebuilt) {
			t.Fatalf("outbound JSON mismatch after NormalizedConfig round-trip:\norig: %s\nrebuilt: %s", out, rebuilt)
		}

		var obj map[string]any
		if err := json.Unmarshal(out, &obj); err != nil {
			t.Fatalf("unmarshal outbound: %v", err)
		}
		stream := obj["streamSettings"].(map[string]any)
		xs := stream["xhttpSettings"].(map[string]any)
		if xs["path"] != "/xhttp" || xs["mode"] != "stream-one" || xs["xPaddingBytes"] != "100-1000" {
			t.Fatalf("unexpected xhttpSettings: %#v", xs)
		}
	})

	t.Run("vless_xhttp_extra_all_safe_fields", func(t *testing.T) {
		t.Parallel()
		raw := fmt.Sprintf(
			"vless://%s@203.0.113.11:443?security=reality&sni=cdn.example.com&fp=chrome&pbk=%s&type=xhttp&path=%%2Fapi&extra=%%7B%%22xPaddingBytes%%22%%3A%%22100-1000%%22%%2C%%22scMaxEachPostBytes%%22%%3A1000000%%2C%%22scMinPostsIntervalMs%%22%%3A%%2210-50%%22%%2C%%22scMaxBufferedPosts%%22%%3A30%%2C%%22noGRPCHeader%%22%%3Atrue%%2C%%22noSSEHeader%%22%%3Atrue%%2C%%22xmux%%22%%3A%%7B%%22maxConcurrency%%22%%3A%%2216-32%%22%%2C%%22maxConnections%%22%%3A0%%2C%%22cMaxReuseTimes%%22%%3A%%2264-128%%22%%2C%%22hMaxRequestTimes%%22%%3A%%22600-900%%22%%2C%%22hMaxReusableSecs%%22%%3A%%221800-3000%%22%%2C%%22hKeepAlivePeriod%%22%%3A60%%7D%%7D",
			testUUID, realityPub,
		)
		parsed, err := ParseAndValidate(raw, ValidateOptions{})
		if err != nil {
			t.Fatalf("ParseAndValidate failed: %v", err)
		}
		out, err := parsed.BuildXrayOutbound("egress-2")
		if err != nil {
			t.Fatalf("BuildXrayOutbound failed: %v", err)
		}
		var obj map[string]any
		if err := json.Unmarshal(out, &obj); err != nil {
			t.Fatalf("unmarshal outbound: %v", err)
		}
		xs := obj["streamSettings"].(map[string]any)["xhttpSettings"].(map[string]any)
		if xs["xPaddingBytes"] != "100-1000" ||
			xs["scMaxEachPostBytes"] != "1000000" ||
			xs["scMinPostsIntervalMs"] != "10-50" ||
			int(xs["scMaxBufferedPosts"].(float64)) != 30 ||
			xs["noGRPCHeader"] != true ||
			xs["noSSEHeader"] != true {
			t.Fatalf("unexpected xhttpSettings: %#v", xs)
		}
		xmux := xs["xmux"].(map[string]any)
		if xmux["maxConcurrency"] != "16-32" ||
			xmux["maxConnections"] != "0" ||
			xmux["cMaxReuseTimes"] != "64-128" ||
			xmux["hMaxRequestTimes"] != "600-900" ||
			xmux["hMaxReusableSecs"] != "1800-3000" ||
			int(xmux["hKeepAlivePeriod"].(float64)) != 60 {
			t.Fatalf("unexpected xmux settings: %#v", xmux)
		}
	})

	t.Run("wireguard_always_sets_noKernelTun_true", func(t *testing.T) {
		t.Parallel()
		wgPriv := generateTestWGKey(t)
		wgPub := generateTestWGKey(t)
		raw := fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.250.0.2/32\n\n[Peer]\nPublicKey = %s\nEndpoint = 203.0.113.71:51820\n", wgPriv, wgPub)
		parsed, err := ParseAndValidate(raw, ValidateOptions{})
		if err != nil {
			t.Fatalf("ParseAndValidate wireguard failed: %v", err)
		}
		out, err := parsed.BuildXrayOutbound("egress-wg")
		if err != nil {
			t.Fatalf("BuildXrayOutbound wireguard failed: %v", err)
		}
		var obj map[string]any
		if err := json.Unmarshal(out, &obj); err != nil {
			t.Fatalf("unmarshal outbound: %v", err)
		}
		settings := obj["settings"].(map[string]any)
		if noKernelTun, ok := settings["noKernelTun"].(bool); !ok || !noKernelTun {
			t.Fatalf("expected wireguard settings.noKernelTun=true, got %#v (raw=%s)", settings["noKernelTun"], out)
		}
	})
}
