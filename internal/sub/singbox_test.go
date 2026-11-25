package sub

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestRenderSingBox_ValidConfigStructure(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)

	raw, err := RenderSingBoxAt(p, now)
	if err != nil {
		t.Fatalf("RenderSingBoxAt failed: %v", err)
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("invalid sing-box JSON: %v\n%s", err, string(raw))
	}

	for _, section := range []string{"log", "dns", "inbounds", "outbounds", "route"} {
		if _, ok := doc[section]; !ok {
			t.Errorf("missing top-level section %q", section)
		}
	}

	outbounds, ok := doc["outbounds"].([]any)
	if !ok {
		t.Fatalf("outbounds is not an array")
	}

	byTag := make(map[string]map[string]any, len(outbounds))
	for _, item := range outbounds {
		m, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("outbound entry is not an object")
		}
		tag, _ := m["tag"].(string)
		if tag == "" {
			t.Fatalf("outbound missing tag: %v", m)
		}
		if _, dup := byTag[tag]; dup {
			t.Fatalf("duplicate outbound tag %q", tag)
		}
		byTag[tag] = m
	}

	// Verify selector ("Waygate"), urltest ("Auto"), direct, block.
	sel, ok := byTag["Waygate"]
	if !ok || sel["type"] != "selector" {
		t.Fatalf("missing or invalid Waygate selector: %v", sel)
	}
	if sel["default"] != "Auto" {
		t.Errorf("selector default = %v, want Auto", sel["default"])
	}
	selOuts, _ := sel["outbounds"].([]any)
	if len(selOuts) != 4 {
		t.Fatalf("selector outbounds = %v, want 4 entries (Auto, Relay 1, Exit IPv6, direct)", selOuts)
	}
	for _, ref := range selOuts {
		refTag, _ := ref.(string)
		if _, exists := byTag[refTag]; !exists {
			t.Errorf("selector references nonexistent tag %q", refTag)
		}
	}

	auto, ok := byTag["Auto"]
	if !ok || auto["type"] != "urltest" {
		t.Fatalf("missing or invalid Auto urltest: %v", auto)
	}
	autoOuts, _ := auto["outbounds"].([]any)
	if len(autoOuts) != 2 {
		t.Fatalf("urltest outbounds = %v, want 2 endpoints", autoOuts)
	}

	if dir, ok := byTag["direct"]; !ok || dir["type"] != "direct" {
		t.Errorf("missing direct outbound: %v", dir)
	}
	if blk, ok := byTag["block"]; !ok || blk["type"] != "block" {
		t.Errorf("missing block outbound: %v", blk)
	}

	// Verify VLESS + REALITY + HTTP transport details, including unbracketed IPv6 server.
	v6, ok := byTag["Exit IPv6"]
	if !ok || v6["type"] != "vless" {
		t.Fatalf("missing Exit IPv6 vless outbound: %v", v6)
	}
	if v6["server"] != "2001:db8::10" {
		t.Errorf("ipv6 server = %v, want unbracketed 2001:db8::10", v6["server"])
	}
	if v6["server_port"] != float64(443) {
		t.Errorf("server_port = %v, want 443", v6["server_port"])
	}
	if v6["uuid"] != p.VLESSUUID {
		t.Errorf("uuid = %v, want %q", v6["uuid"], p.VLESSUUID)
	}
	tlsObj, _ := v6["tls"].(map[string]any)
	if tlsObj["enabled"] != true || tlsObj["server_name"] != "exit.example.com" {
		t.Errorf("unexpected tls block: %v", tlsObj)
	}
	realityObj, _ := tlsObj["reality"].(map[string]any)
	if realityObj["enabled"] != true || realityObj["public_key"] != "test-reality-pubkey-example-0002" {
		t.Errorf("unexpected reality block: %v", realityObj)
	}
	transportObj, _ := v6["transport"].(map[string]any)
	if transportObj["type"] != "http" || transportObj["path"] != "/xhttp" {
		t.Errorf("unexpected transport block: %v", transportObj)
	}
}

func TestRenderSingBox_TagDeduplicationAndReservedCollisions(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Label:     "Relay",
			Host:      "198.51.100.10",
			Port:      443,
			SNI:       "relay.example.com",
			PublicKey: "test-reality-pubkey-example-0001",
			Family:    "ipv4",
		},
		{
			Label:     "Relay",
			Host:      "2001:db8::10",
			Port:      443,
			SNI:       "relay.example.com",
			PublicKey: "test-reality-pubkey-example-0001",
			Family:    "ipv6",
		},
		{
			Label:     "Waygate",
			Host:      "203.0.113.10",
			Port:      443,
			SNI:       "exit.example.com",
			PublicKey: "test-reality-pubkey-example-0002",
		},
	}

	raw, err := RenderSingBoxAt(p, now)
	if err != nil {
		t.Fatalf("RenderSingBoxAt failed: %v", err)
	}

	var doc struct {
		Outbounds []struct {
			Type      string   `json:"type"`
			Tag       string   `json:"tag"`
			Outbounds []string `json:"outbounds"`
		} `json:"outbounds"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	seen := make(map[string]bool)
	vlessCount := 0
	for _, ob := range doc.Outbounds {
		if seen[ob.Tag] {
			t.Fatalf("duplicate outbound tag %q", ob.Tag)
		}
		seen[ob.Tag] = true
		if ob.Type == "vless" {
			vlessCount++
			if ob.Tag == "Waygate" || ob.Tag == "Auto" || ob.Tag == "direct" || ob.Tag == "block" {
				t.Fatalf("vless outbound collided with reserved tag %q", ob.Tag)
			}
		}
	}
	if vlessCount != 3 {
		t.Fatalf("expected 3 vless outbounds, got %d", vlessCount)
	}
}

func TestRenderSingBox_EmptyEndpointsAndInactive(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	pEmpty := sampleActiveProfile(now)
	pEmpty.Endpoints = nil
	raw, err := RenderSingBoxAt(pEmpty, now)
	if err != nil {
		t.Fatalf("empty active profile failed: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("invalid JSON for empty active profile: %v", err)
	}

	pDisabled := sampleActiveProfile(now)
	pDisabled.Status = StatusDisabled
	if out, err := RenderSingBoxAt(pDisabled, now); !errors.Is(err, ErrProfileInactive) || len(out) != 0 {
		t.Fatalf("expected ErrProfileInactive for disabled profile, got err=%v len=%d", err, len(out))
	}
}
