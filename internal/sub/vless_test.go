package sub

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"
)

func sampleActiveProfile(now time.Time) *Profile {
	exp := now.Add(30 * 24 * time.Hour)
	return &Profile{
		Username:            "alice",
		VLESSUUID:           "00000000-0000-4000-8000-000000000001",
		SubToken:            "test_sub_token_00001",
		Status:              StatusActive,
		TrafficLimitBytes:   100 * 1024 * 1024 * 1024,
		TrafficUsedBytes:    25 * 1024 * 1024 * 1024,
		ExpireAt:            &exp,
		ProfileTitle:        "Waygate Personal",
		UpdateIntervalHours: 12,
		SubscriptionURL:     "https://sub.example.com/s/test_sub_token_00001",
		Endpoints: []Endpoint{
			{
				Label:         "Relay 1",
				Role:          "relay",
				Host:          "198.51.100.10",
				Port:          443,
				SNI:           "relay.example.com",
				PublicKey:     "test-reality-pubkey-example-0001",
				ShortID:       "0102030405060708",
				Fingerprint:   "chrome",
				XHTTPPath:     "/xhttp",
				XHTTPMode:     "stream-one",
				XPaddingBytes: "100-1000",
				Slot:          0,
				Family:        "ipv4",
			},
			{
				Label:         "Exit IPv6",
				Role:          "exit",
				Host:          "2001:db8::10",
				Port:          443,
				SNI:           "exit.example.com",
				PublicKey:     "test-reality-pubkey-example-0002",
				ShortID:       "1112131415161718",
				Fingerprint:   "firefox",
				XHTTPPath:     "/xhttp",
				XHTTPMode:     "stream-one",
				XPaddingBytes: "120-800",
				Slot:          0,
				Family:        "ipv6",
			},
		},
	}
}

func TestRenderVLESS_ValidIPv4IPv6AndDefaults(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	// Add a third endpoint with pre-bracketed IPv6 and omitted optional defaults.
	p.Endpoints = append(p.Endpoints, Endpoint{
		Label:     "Exit #2 / Host?",
		Role:      "exit",
		Host:      "[2001:db8::20]",
		SNI:       "exit2.example.com",
		PublicKey: "test-reality-pubkey-example-0003",
		ShortID:   "a1a2a3a4",
	})

	encoded, err := RenderVLESSAt(p, now)
	if err != nil {
		t.Fatalf("RenderVLESSAt failed: %v", err)
	}

	rawBytes, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("base64 decode failed: %v", err)
	}

	lines := strings.Split(string(rawBytes), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 VLESS URIs, got %d: %q", len(lines), string(rawBytes))
	}

	// Verify URI 1 (IPv4).
	if !strings.Contains(lines[0], "path=%2Fxhttp") {
		t.Errorf("expected path=%%2Fxhttp in URI 1, got %q", lines[0])
	}
	if !strings.HasSuffix(lines[0], "#Relay%201") {
		t.Errorf("expected %%20-escaped fragment in URI 1, got %q", lines[0])
	}
	u1, err := url.Parse(lines[0])
	if err != nil {
		t.Fatalf("parse URI 1 failed: %v", err)
	}
	if u1.Scheme != "vless" {
		t.Errorf("scheme = %q, want vless", u1.Scheme)
	}
	if u1.User.Username() != p.VLESSUUID {
		t.Errorf("uuid = %q, want %q", u1.User.Username(), p.VLESSUUID)
	}
	if u1.Host != "198.51.100.10:443" {
		t.Errorf("host = %q, want 198.51.100.10:443", u1.Host)
	}
	q1 := u1.Query()
	checks := map[string]string{
		"encryption": "none",
		"security":   "reality",
		"sni":        "relay.example.com",
		"fp":         "chrome",
		"pbk":        "test-reality-pubkey-example-0001",
		"sid":        "0102030405060708",
		"type":       "xhttp",
		"mode":       "stream-one",
		"path":       "/xhttp",
	}
	for k, want := range checks {
		if got := q1.Get(k); got != want {
			t.Errorf("query %q = %q, want %q", k, got, want)
		}
	}
	var extra1 map[string]string
	if err := json.Unmarshal([]byte(q1.Get("extra")), &extra1); err != nil {
		t.Fatalf("extra JSON invalid: %v (%q)", err, q1.Get("extra"))
	}
	if extra1["xPaddingBytes"] != "100-1000" {
		t.Errorf("extra.xPaddingBytes = %q, want 100-1000", extra1["xPaddingBytes"])
	}
	if u1.Fragment != "Relay 1" {
		t.Errorf("fragment = %q, want %q", u1.Fragment, "Relay 1")
	}

	// Verify URI 2 (IPv6 bracketing).
	u2, err := url.Parse(lines[1])
	if err != nil {
		t.Fatalf("parse URI 2 failed: %v", err)
	}
	if u2.Host != "[2001:db8::10]:443" {
		t.Errorf("ipv6 host = %q, want [2001:db8::10]:443", u2.Host)
	}
	if u2.Query().Get("fp") != "firefox" {
		t.Errorf("fp = %q, want firefox", u2.Query().Get("fp"))
	}

	// Verify URI 3 (pre-bracketed IPv6 not double-bracketed + defaults + special label chars).
	u3, err := url.Parse(lines[2])
	if err != nil {
		t.Fatalf("parse URI 3 failed: %v", err)
	}
	if u3.Host != "[2001:db8::20]:443" {
		t.Errorf("pre-bracketed ipv6 host = %q, want [2001:db8::20]:443", u3.Host)
	}
	if u3.Query().Get("fp") != "chrome" || u3.Query().Get("mode") != "stream-one" || u3.Query().Get("path") != "/xhttp" {
		t.Errorf("defaults not applied in URI 3: %v", u3.Query())
	}
	if u3.Fragment != "Exit #2 / Host?" {
		t.Errorf("fragment = %q, want %q", u3.Fragment, "Exit #2 / Host?")
	}
}

func TestRenderVLESS_LabelNewlineCannotInjectExtraLine(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = p.Endpoints[:1]
	p.Endpoints[0].Label = "Relay\nvless://00000000-0000-4000-8000-000000000099@203.0.113.99:443#Evil"

	encoded, err := RenderVLESSAt(p, now)
	if err != nil {
		t.Fatalf("RenderVLESSAt failed: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("base64 decode failed: %v", err)
	}
	lines := strings.Split(string(raw), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 line after escaping newline in label, got %d: %q", len(lines), string(raw))
	}
	if !strings.Contains(lines[0], "%0A") {
		t.Errorf("expected newline in label to be percent-encoded, got %q", lines[0])
	}
}

func TestRenderVLESS_InactiveProfilesFailClosed(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Minute)

	cases := []struct {
		name   string
		mutate func(*Profile)
	}{
		{"disabled", func(p *Profile) { p.Status = StatusDisabled }},
		{"expired_status", func(p *Profile) { p.Status = StatusExpired }},
		{"limited_status", func(p *Profile) { p.Status = StatusLimited }},
		{"expired_time", func(p *Profile) { p.ExpireAt = &past }},
		{"expired_exact_boundary", func(p *Profile) { eq := now; p.ExpireAt = &eq }},
		{"traffic_exhausted", func(p *Profile) { p.TrafficUsedBytes = p.TrafficLimitBytes }},
		{"traffic_over_limit", func(p *Profile) { p.TrafficUsedBytes = p.TrafficLimitBytes + 1 }},
		{"unknown_status", func(p *Profile) { p.Status = UserStatus("mystery") }},
		{"empty_status", func(p *Profile) { p.Status = "" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := sampleActiveProfile(now)
			tc.mutate(p)
			out, err := RenderVLESSAt(p, now)
			if !errors.Is(err, ErrProfileInactive) {
				t.Fatalf("expected ErrProfileInactive, got err=%v out=%q", err, out)
			}
			if out != "" {
				t.Fatalf("expected empty output on inactive profile, got %q", out)
			}
		})
	}
}

func TestRenderVLESS_InvalidProfileInputsFailClosed(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name   string
		mutate func(*Profile)
	}{
		{"invalid_uuid", func(p *Profile) { p.VLESSUUID = "not-a-uuid" }},
		{"empty_host", func(p *Profile) { p.Endpoints[0].Host = "" }},
		{"host_with_newline", func(p *Profile) { p.Endpoints[0].Host = "198.51.100.10\n" }},
		{"host_with_path", func(p *Profile) { p.Endpoints[0].Host = "relay.example.com/evil" }},
		{"invalid_port_high", func(p *Profile) { p.Endpoints[0].Port = 70000 }},
		{"invalid_port_negative", func(p *Profile) { p.Endpoints[0].Port = -1 }},
		{"sni_with_newline", func(p *Profile) { p.Endpoints[0].SNI = "relay.example.com\nevil" }},
		{"sni_with_space", func(p *Profile) { p.Endpoints[0].SNI = "relay.example.com evil" }},
		{"ipv6_with_zone", func(p *Profile) { p.Endpoints[0].Host = "2001:db8::1%eth0" }},
		{"flow_with_newline", func(p *Profile) {
			p.Endpoints[0].Transport = TransportTCP
			p.Endpoints[0].Flow = "xtls-rprx-vision\nevil"
		}},
		{"flow_with_space", func(p *Profile) {
			p.Endpoints[0].Transport = TransportTCP
			p.Endpoints[0].Flow = "xtls-rprx-vision evil"
		}},
		{"flow_with_tab", func(p *Profile) {
			p.Endpoints[0].Transport = TransportVision
			p.Endpoints[0].Flow = "xtls-rprx-vision\tbad"
		}},
		{"flow_with_control_on_xhttp", func(p *Profile) { p.Endpoints[0].Flow = "bad\x00flow" }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := sampleActiveProfile(now)
			tc.mutate(p)
			out, err := RenderVLESSAt(p, now)
			if !errors.Is(err, ErrInvalidProfile) {
				t.Fatalf("expected ErrInvalidProfile, got err=%v out=%q", err, out)
			}
		})
	}
}

func TestRenderVLESS_EmptyEndpointsActive(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = nil

	out, err := RenderVLESSAt(p, now)
	if err != nil {
		t.Fatalf("unexpected error for empty endpoints: %v", err)
	}
	if out != "" {
		t.Fatalf("expected empty base64 string, got %q", out)
	}
}

func TestRenderVLESS_VisionAndTCPTransport(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Label:       "Relay Vision",
			Role:        "relay",
			Host:        "198.51.100.10",
			Port:        443,
			SNI:         "relay.example.com",
			PublicKey:   "test-reality-pubkey-example-0001",
			ShortID:     "0102030405060708",
			Fingerprint: "chrome",
			Transport:   TransportVision,
		},
		{
			Label:       "Exit TCP",
			Role:        "exit",
			Host:        "2001:db8::10",
			Port:        443,
			SNI:         "exit.example.com",
			PublicKey:   "test-reality-pubkey-example-0002",
			ShortID:     "1112131415161718",
			Fingerprint: "firefox",
			Transport:   TransportTCP,
		},
	}

	encoded, err := RenderVLESSAt(p, now)
	if err != nil {
		t.Fatalf("RenderVLESSAt(vision) failed: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("base64 decode failed: %v", err)
	}
	lines := strings.Split(string(raw), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 URIs, got %d: %q", len(lines), string(raw))
	}

	want0 := "vless://00000000-0000-4000-8000-000000000001@198.51.100.10:443?encryption=none&flow=xtls-rprx-vision&security=reality&sni=relay.example.com&fp=chrome&pbk=test-reality-pubkey-example-0001&sid=0102030405060708&type=tcp#Relay%20Vision"
	if lines[0] != want0 {
		t.Errorf("vision URI mismatch:\ngot:  %s\nwant: %s", lines[0], want0)
	}

	want1 := "vless://00000000-0000-4000-8000-000000000001@[2001:db8::10]:443?encryption=none&flow=xtls-rprx-vision&security=reality&sni=exit.example.com&fp=firefox&pbk=test-reality-pubkey-example-0002&sid=1112131415161718&type=tcp#Exit%20TCP"
	if lines[1] != want1 {
		t.Errorf("tcp URI mismatch:\ngot:  %s\nwant: %s", lines[1], want1)
	}

	for i, line := range lines {
		u, err := url.Parse(line)
		if err != nil {
			t.Fatalf("parse URI %d failed: %v", i, err)
		}
		q := u.Query()
		for _, omitted := range []string{"mode", "path", "extra"} {
			if q.Has(omitted) {
				t.Errorf("URI %d unexpectedly includes %q: %s", i, omitted, line)
			}
		}
	}
}
