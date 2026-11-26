package sub

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestRenderHTML_ActiveSelfContainedPage(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)

	htmlOut, err := RenderHTMLAt(p, now)
	if err != nil {
		t.Fatalf("RenderHTMLAt failed: %v", err)
	}

	requiredSnippets := []string{
		"<!DOCTYPE html>",
		"Waygate Personal",
		"alice",
		`badge-active">active</span>`,
		"25.00 GiB / 100.00 GiB",
		`<progress value="25" max="100"></progress>`,
		"2026-05-31 12:00 UTC",
		`<svg xmlns="http://www.w3.org/2000/svg"`,
		`id="sub-url-input"`,
		`id="copy-sub-btn"`,
		`href="?format=vless"`,
		`href="?format=singbox"`,
		`href="?format=clash"`,
		`href="happ://add/https://sub.example.com/s/test_sub_token_00001"`,
		`href="v2rayng://install-sub?url=`,
		`href="hiddify://import/https://sub.example.com/s/test_sub_token_00001"`,
		`href="streisand://import/https://sub.example.com/s/test_sub_token_00001"`,
		`href="shadowrocket://add/sub://`,
		"Happ, v2rayNG, Hiddify, Streisand, and Mihomo/Clash",
		"Relay 1",
		"Exit IPv6",
	}
	for _, want := range requiredSnippets {
		if !strings.Contains(htmlOut, want) {
			t.Errorf("HTML output missing %q", want)
		}
	}

	if strings.Contains(htmlOut, "v2rayng://install-config") {
		t.Errorf("HTML must use v2rayng://install-sub?url=, not legacy v2rayng://install-config")
	}

	// Ensure html/template did not mangle custom deep-link schemes.
	if strings.Contains(htmlOut, "ZgotmplZ") {
		t.Fatalf("HTML contains template safety marker ZgotmplZ")
	}

	// Ensure zero raw VLESS secrets (UUID / Reality public key) are exposed in HTML.
	if strings.Contains(htmlOut, p.VLESSUUID) {
		t.Errorf("HTML unexpectedly leaked VLESS UUID")
	}
	if strings.Contains(htmlOut, p.Endpoints[0].PublicKey) {
		t.Errorf("HTML unexpectedly leaked Reality public key")
	}
}

func TestRenderHTML_ZeroExternalAssetsAndValidCSPHashes(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)

	htmlOut, err := RenderHTMLAt(p, now)
	if err != nil {
		t.Fatalf("RenderHTMLAt failed: %v", err)
	}

	// Remove the user's own subscription URL and the XML SVG namespace URI,
	// then assert ZERO remaining http://, https://, or protocol-relative // URLs exist.
	scrubbed := strings.ReplaceAll(htmlOut, p.SubscriptionURL, "")
	scrubbed = strings.ReplaceAll(scrubbed, `http://www.w3.org/2000/svg`, "")
	scrubbed = strings.ReplaceAll(scrubbed, "https%3A%2F%2Fsub.example.com%2Fs%2Ftest_sub_token_00001", "")
	// Also scrub custom deep-link prefixes (scheme://) which are local app launchers, not network URLs.
	for _, scheme := range []string{"happ://", "v2rayng://", "hiddify://", "streisand://", "shadowrocket://add/sub://"} {
		scrubbed = strings.ReplaceAll(scrubbed, scheme, "")
	}

	externalURLRe := regexp.MustCompile(`(?i)(https?://|//|<script[^>]+src=|<link[^>]+href=|<img[^>]+src=|@import)`)
	if match := externalURLRe.FindString(scrubbed); match != "" {
		t.Fatalf("HTML contains forbidden external resource or URL reference: %q", match)
	}

	// Verify exact CSP SHA-256 hashes match the emitted <style> and <script> blocks.
	csp := HTMLContentSecurityPolicy()
	if strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
		t.Fatalf("CSP must not contain unsafe-inline or unsafe-eval: %q", csp)
	}
	for _, directive := range []string{"default-src 'none'", "frame-ancestors 'none'", "base-uri 'none'", "object-src 'none'"} {
		if !strings.Contains(csp, directive) {
			t.Errorf("CSP missing directive %q: %q", directive, csp)
		}
	}

	styleRe := regexp.MustCompile(`(?s)<style>(.*?)</style>`)
	styleMatch := styleRe.FindStringSubmatch(htmlOut)
	if len(styleMatch) != 2 {
		t.Fatal("missing <style> block in HTML")
	}
	styleSum := sha256.Sum256([]byte(styleMatch[1]))
	wantStyleHash := "'sha256-" + base64.StdEncoding.EncodeToString(styleSum[:]) + "'"
	if !strings.Contains(csp, wantStyleHash) {
		t.Errorf("CSP missing exact style hash %s; csp=%q", wantStyleHash, csp)
	}

	scriptRe := regexp.MustCompile(`(?s)<script>(.*?)</script>`)
	scriptMatch := scriptRe.FindStringSubmatch(htmlOut)
	if len(scriptMatch) != 2 {
		t.Fatal("missing <script> block in active HTML")
	}
	scriptSum := sha256.Sum256([]byte(scriptMatch[1]))
	wantScriptHash := "'sha256-" + base64.StdEncoding.EncodeToString(scriptSum[:]) + "'"
	if !strings.Contains(csp, wantScriptHash) {
		t.Errorf("CSP missing exact script hash %s; csp=%q", wantScriptHash, csp)
	}
}

func TestRenderHTML_InactiveProfilesNeverLeakEndpointsOrDeepLinks(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)

	cases := []struct {
		name       string
		wantBadge  string
		wantNotice string
		mutate     func(*Profile)
	}{
		{"disabled", "disabled", "disabled", func(p *Profile) { p.Status = StatusDisabled }},
		{"expired", "expired", "expired", func(p *Profile) { p.Status = StatusExpired }},
		{"expired_time", "expired", "expired", func(p *Profile) { p.ExpireAt = &past }},
		{"limited", "limited", "traffic limit", func(p *Profile) { p.Status = StatusLimited }},
		{"limited_bytes", "limited", "traffic limit", func(p *Profile) { p.TrafficUsedBytes = p.TrafficLimitBytes }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := sampleActiveProfile(now)
			tc.mutate(p)

			htmlOut, err := RenderHTMLAt(p, now)
			if err != nil {
				t.Fatalf("RenderHTMLAt failed: %v", err)
			}

			if !strings.Contains(htmlOut, `badge-`+tc.wantBadge+`">`+tc.wantBadge+`</span>`) {
				t.Errorf("expected status badge %q", tc.wantBadge)
			}
			if !strings.Contains(strings.ToLower(htmlOut), tc.wantNotice) {
				t.Errorf("expected inactive notice mentioning %q", tc.wantNotice)
			}

			forbidden := []string{
				"<svg",
				"happ://",
				"v2rayng://",
				"hiddify://",
				"streisand://",
				"shadowrocket://",
				"?format=vless",
				"?format=singbox",
				"?format=clash",
				"vless://",
				"Relay 1",
				"Exit IPv6",
				"198.51.100.10",
				"2001:db8::10",
				"relay.example.com",
				p.VLESSUUID,
				p.Endpoints[0].PublicKey,
			}
			for _, bad := range forbidden {
				if strings.Contains(htmlOut, bad) {
					t.Errorf("inactive HTML leaked forbidden content %q", bad)
				}
			}
		})
	}
}

func TestRenderHTML_XSSAndUnsafeURLProtection(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	p := sampleActiveProfile(now)
	p.ProfileTitle = `<script>alert("xss")</script>`
	p.Username = `"><img src=x onerror=alert(1)>`
	p.Endpoints[0].Label = `<svg onload=alert(1)>`

	htmlOut, err := RenderHTMLAt(p, now)
	if err != nil {
		t.Fatalf("RenderHTMLAt failed: %v", err)
	}
	if strings.Contains(htmlOut, `<script>alert`) || strings.Contains(htmlOut, `<img src=x`) || strings.Contains(htmlOut, `<svg onload`) {
		t.Fatalf("XSS payload was not properly escaped:\n%s", htmlOut)
	}

	// Unsafe SubscriptionURL schemes must fail closed.
	for _, badURL := range []string{
		"javascript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"https://sub.example.com/s/tok\" onclick=\"alert(1)",
		"https://user:pass@sub.example.com/s/test_sub_token_00001",
		"https://sub.example.com/s/tok\nEvil",
	} {
		pBad := sampleActiveProfile(now)
		pBad.SubscriptionURL = badURL
		if _, err := RenderHTMLAt(pBad, now); !errors.Is(err, ErrInvalidProfile) {
			t.Errorf("expected ErrInvalidProfile for unsafe SubscriptionURL %q, got %v", badURL, err)
		}
	}
}

func TestRenderHTML_CompatNoteOnlyForActiveXHTTP(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	for _, tr := range []string{TransportTCP, TransportVision} {
		pNative := sampleActiveProfile(now)
		for i := range pNative.Endpoints {
			pNative.Endpoints[i].Transport = tr
		}
		htmlNative, err := RenderHTMLAt(pNative, now)
		if err != nil {
			t.Fatalf("RenderHTMLAt(%s) failed: %v", tr, err)
		}
		if strings.Contains(htmlNative, `class="compat-note"`) || strings.Contains(htmlNative, "Xray XHTTP") {
			t.Errorf("non-XHTTP (%s) active profile should not render XHTTP compatibility note", tr)
		}
	}

	pDisabled := sampleActiveProfile(now)
	pDisabled.Status = StatusDisabled
	htmlDisabled, err := RenderHTMLAt(pDisabled, now)
	if err != nil {
		t.Fatalf("RenderHTMLAt(disabled) failed: %v", err)
	}
	if strings.Contains(htmlDisabled, `class="compat-note"`) || strings.Contains(htmlDisabled, "Xray XHTTP") {
		t.Errorf("inactive profile must not render XHTTP compatibility note")
	}
}
