package sub

import (
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderHTML_ActiveSelfContainedPage(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)

	htmlOut, err := RenderHTMLAt(p, now)
	require.NoError(t, err, "RenderHTMLAt")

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
		`href="v2raytun://import/https%3A%2F%2Fsub.example.com%2Fs%2Ftest_sub_token_00001"`,
		`href="hiddify://import/https://sub.example.com/s/test_sub_token_00001"`,
		`href="streisand://import/https://sub.example.com/s/test_sub_token_00001"`,
		`href="shadowrocket://add/sub://`,
		`href="clash://install-config?url=`,
		`href="sing-box://import-remote-profile?url=https%3A%2F%2Fsub.example.com%2Fs%2Ftest_sub_token_00001#Waygate%20Personal"`,
		"Clash Verge / Mihomo",
		"Happ, v2rayNG, Hiddify, Streisand, and Mihomo/Clash",
		`data-en="Account:"`,
	}
	for _, want := range requiredSnippets {
		assert.Contains(t, htmlOut, want)
	}

	// Default subscription page must not expose the noisy Available Nodes list.
	assert.NotContains(t, htmlOut, "Available Nodes")
	assert.NotContains(t, htmlOut, "Доступные узлы")

	assert.Contains(t, htmlOut, ">Install one of the recommended apps for iOS.</li>")
	assert.NotContains(t, htmlOut, ">1. ")
	assert.NotContains(t, htmlOut, ">2. ")
	assert.NotContains(t, htmlOut, ">3. ")
	assert.Contains(t, htmlOut, "white-space:nowrap")

	assert.NotContains(t, htmlOut, "v2rayng://install-config", "HTML must use v2rayng://install-sub?url=, not legacy v2rayng://install-config")

	// Ensure html/template did not mangle custom deep-link schemes.
	require.NotContains(t, htmlOut, "ZgotmplZ", "HTML contains template safety marker ZgotmplZ")

	// Ensure zero raw VLESS secrets (UUID / Reality public key) are exposed in HTML.
	assert.NotContains(t, htmlOut, p.VLESSUUID, "HTML unexpectedly leaked VLESS UUID")
	assert.NotContains(t, htmlOut, p.Endpoints[0].PublicKey, "HTML unexpectedly leaked Reality public key")
}

func TestRenderHTML_ZeroExternalAssetsAndValidCSPHashes(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)

	htmlOut, err := RenderHTMLAt(p, now)
	require.NoError(t, err, "RenderHTMLAt")

	// Remove the user's own subscription URL and the XML SVG namespace URI,
	// then assert ZERO remaining http://, https://, or protocol-relative // URLs exist.
	scrubbed := strings.ReplaceAll(htmlOut, p.SubscriptionURL, "")
	scrubbed = strings.ReplaceAll(scrubbed, `http://www.w3.org/2000/svg`, "")
	scrubbed = strings.ReplaceAll(scrubbed, "https%3A%2F%2Fsub.example.com%2Fs%2Ftest_sub_token_00001", "")
	// Also scrub custom deep-link prefixes (scheme://) which are local app launchers, not network URLs.
	for _, scheme := range []string{"happ://", "v2rayng://", "v2raytun://", "hiddify://", "streisand://", "shadowrocket://add/sub://", "clash://", "sing-box://"} {
		scrubbed = strings.ReplaceAll(scrubbed, scheme, "")
	}

	externalURLRe := regexp.MustCompile(`(?i)(https?://|//|<script[^>]+src=|<link[^>]+href=|<img[^>]+src=|@import)`)
	require.NotRegexp(t, externalURLRe, scrubbed, "HTML contains forbidden external resource or URL reference")

	// Verify exact CSP SHA-256 hashes match the emitted <style> and <script> blocks.
	csp := HTMLContentSecurityPolicy()
	require.NotContains(t, csp, "unsafe-inline")
	require.NotContains(t, csp, "unsafe-eval")
	for _, directive := range []string{"default-src 'none'", "frame-ancestors 'none'", "base-uri 'none'", "object-src 'none'"} {
		assert.Contains(t, csp, directive)
	}

	styleRe := regexp.MustCompile(`(?s)<style>(.*?)</style>`)
	styleMatch := styleRe.FindStringSubmatch(htmlOut)
	require.Len(t, styleMatch, 2, "missing <style> block in HTML")
	styleSum := sha256.Sum256([]byte(styleMatch[1]))
	wantStyleHash := "'sha256-" + base64.StdEncoding.EncodeToString(styleSum[:]) + "'"
	assert.Contains(t, csp, wantStyleHash)

	scriptRe := regexp.MustCompile(`(?s)<script>(.*?)</script>`)
	scriptMatch := scriptRe.FindStringSubmatch(htmlOut)
	require.Len(t, scriptMatch, 2, "missing <script> block in active HTML")
	scriptSum := sha256.Sum256([]byte(scriptMatch[1]))
	wantScriptHash := "'sha256-" + base64.StdEncoding.EncodeToString(scriptSum[:]) + "'"
	assert.Contains(t, csp, wantScriptHash)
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
			require.NoError(t, err, "RenderHTMLAt")

			assert.Contains(t, htmlOut, `badge-`+tc.wantBadge+`">`+tc.wantBadge+`</span>`)
			assert.Contains(t, strings.ToLower(htmlOut), tc.wantNotice)

			forbidden := []string{
				`role="img"`,
				`aria-label="Subscription QR code"`,
				`class="qr-box"`,
				`data-qr-format`,
				`id="qr-toggle-btn"`,
				"happ://",
				"v2rayng://",
				"v2raytun://",
				"hiddify://",
				"streisand://",
				"shadowrocket://",
				"clash://",
				"sing-box://",
				"?format=vless",
				"?format=singbox",
				"?format=clash",
				"?format=json",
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
				assert.NotContainsf(t, htmlOut, bad, "inactive HTML leaked forbidden content %q", bad)
			}
			// Only the static inline BrandMark SVG is allowed on inactive profiles (never QR SVGs).
			assert.Equal(t, 1, strings.Count(htmlOut, "<svg"), "inactive HTML must contain only the static BrandMark SVG")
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
	require.NoError(t, err, "RenderHTMLAt")
	assert.NotContains(t, htmlOut, `<script>alert`)
	assert.NotContains(t, htmlOut, `<img src=x`)
	assert.NotContains(t, htmlOut, `<svg onload`)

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
		_, err := RenderHTMLAt(pBad, now)
		require.ErrorIsf(t, err, ErrInvalidProfile, "unsafe SubscriptionURL %q", badURL)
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
		require.NoErrorf(t, err, "RenderHTMLAt(%s)", tr)
		assert.NotContainsf(t, htmlNative, `class="compat-note"`, "non-XHTTP (%s) active profile should not render compat note", tr)
		assert.NotContainsf(t, htmlNative, "Xray XHTTP", "non-XHTTP (%s) active profile should not render Xray XHTTP note", tr)
	}

	pDisabled := sampleActiveProfile(now)
	pDisabled.Status = StatusDisabled
	htmlDisabled, err := RenderHTMLAt(pDisabled, now)
	require.NoError(t, err, "RenderHTMLAt(disabled)")
	assert.NotContains(t, htmlDisabled, `class="compat-note"`)
	assert.NotContains(t, htmlDisabled, "Xray XHTTP")
}

func TestRenderHTML_BadgesDownloadsAndFormatQRs(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Label:          "EU L4 Relay",
			Host:           "203.0.113.10",
			Port:           8443,
			Family:         "ipv4",
			Protocol:       ProtocolVLESS,
			Security:       SecurityReality,
			SNI:            "l4.example.com",
			PublicKey:      "test-reality-pubkey-example-0999",
			ShortID:        "01020304",
			Transport:      TransportXHTTP,
			SourceCoreType: "xray",
			EntryCoreType:  "haproxy",
		},
		{
			Label:         "Direct HTTPUpgrade",
			Host:          "2001:db8::99",
			Port:          443,
			Family:        "ipv6",
			Security:      SecurityTLS,
			SNI:           "hu.example.com",
			Transport:     TransportHTTPUpgrade,
			XHTTPPath:     "/hu",
			EntryCoreType: "xray",
		},
	}

	htmlOut, err := RenderHTMLAt(p, now)
	require.NoError(t, err)

	for _, want := range []string{
		`href="?format=vless"`,
		`href="?format=xray" download="waygate-xray.json"`,
		`href="?format=singbox" download="waygate-singbox.json"`,
		`href="?format=clash" download="waygate-clash.yaml"`,
		`href="?format=json"`,
		`data-qr-format="vless"`,
		`data-qr-format="xray"`,
		`data-qr-format="clash"`,
		`data-qr-format="singbox"`,
		"EU L4 Relay",
		"Direct HTTPUpgrade",
		"VLESS",
		"XHTTP",
		"HTTPUpgrade",
		"REALITY",
		"TLS",
		"L4 Relay: haproxy -> xray",
	} {
		assert.Contains(t, htmlOut, want)
	}
	assert.NotContains(t, htmlOut, p.VLESSUUID)
	assert.NotContains(t, htmlOut, p.Endpoints[0].PublicKey)
	assert.NotContains(t, htmlOut, "203.0.113.10")

	// Inactive profile must not leak L4-relay badges or format QR codes.
	p.Status = StatusDisabled
	disabledOut, err := RenderHTMLAt(p, now)
	require.NoError(t, err)
	assert.NotContains(t, disabledOut, "EU L4 Relay")
	assert.NotContains(t, disabledOut, "L4 Relay:")
	assert.NotContains(t, disabledOut, "data-qr-format")
	assert.NotContains(t, disabledOut, "?format=xray")
}

func TestRenderHTML_AccessibilityFocusReducedMotionAndTablist(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)

	htmlOut, err := RenderHTMLAt(p, now)
	require.NoError(t, err)

	for _, want := range []string{
		`class="brand-mark"`,
		":focus-visible{outline:2px solid var(--focus-ring)",
		"@media (prefers-reduced-motion:reduce)",
		"font-size:1rem",
		`id="os-tab-ios"`,
		`aria-controls="os-panel-ios"`,
		`id="os-panel-ios"`,
		`aria-labelledby="os-tab-ios"`,
		`tabindex="0"`,
		`tabindex="-1"`,
		"ArrowRight",
		"ArrowLeft",
	} {
		assert.Contains(t, htmlOut, want)
	}
	assert.NotContains(t, htmlOut, `<span class="btn">`)
}

func TestRenderHTML_EmeraldTealBrandMobileFirstAndProgressStyling(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.TrafficUsedBytes = 0

	htmlOut, err := RenderHTMLAt(p, now)
	require.NoError(t, err)

	// Unified Emerald-Teal dark/light palette tokens and inline SVG BrandMark.
	assert.Contains(t, htmlOut, "--bg:#0b111e")
	assert.Contains(t, htmlOut, "--accent:#14b8a6")
	assert.Contains(t, htmlOut, "--cta-bg:#0f766e")
	assert.Contains(t, htmlOut, `class="brand-mark" aria-hidden="true"><svg viewBox="0 0 32 32"`)

	// Cross-browser styled <progress> track prevents glaring white bar at 0%.
	assert.Contains(t, htmlOut, `<progress value="0" max="100"></progress>`)
	assert.Contains(t, htmlOut, "progress::-webkit-progress-bar")
	assert.Contains(t, htmlOut, "progress::-moz-progress-bar")

	// Pure-CSS theme toggle labels prevent inverted "Dark theme" in sandboxed/no-JS dark previews.
	assert.Contains(t, htmlOut, `class="theme-lbl-to-light"`)
	assert.Contains(t, htmlOut, `class="theme-lbl-to-dark"`)
	assert.Contains(t, htmlOut, `:root[data-theme="system"] .theme-lbl-to-light`)

	// Mobile-first layout: Quick Setup + OS-detected primary CTA before Subscription Link & QR toggle.
	quickIdx := strings.Index(htmlOut, `data-en="Quick Setup"`)
	subLinkIdx := strings.Index(htmlOut, `id="sub-url-input"`)
	assert.Positive(t, quickIdx)
	assert.Greater(t, subLinkIdx, quickIdx, "Quick Setup primary CTA must precede Subscription Link & QR")
	assert.Contains(t, htmlOut, `class="btn btn-primary btn-cta"`)
	assert.Contains(t, htmlOut, `id="qr-toggle-btn"`)
	assert.Contains(t, htmlOut, `id="qr-collapse-wrap"`)
	assert.Contains(t, htmlOut, "min-height:44px")

	// No duplicated "Open in App" grid inside Subscription Link card.
	assert.NotContains(t, htmlOut, `data-en="Open in App"`)
	assert.NotContains(t, htmlOut, `data-deeplinks-panel`)
}

func TestRenderHTML_LocalStorageGuardedForSandboxedIframes(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	htmlOut, err := RenderHTMLAt(sampleActiveProfile(now), now)
	require.NoError(t, err)

	// Every localStorage access in the embedded script must be wrapped in try/catch
	// so sandboxed preview iframes (without allow-same-origin) never throw SecurityError.
	assert.Contains(t, htmlOut, `try{return window.localStorage.getItem(k);}catch(e){return null;}`)
	assert.Contains(t, htmlOut, `try{window.localStorage.setItem(k,v);}catch(e){}`)
	assert.Equal(t, 2, strings.Count(htmlPageJS, "localStorage"), "all localStorage reads/writes must route through safeGet/safeSet")
}
