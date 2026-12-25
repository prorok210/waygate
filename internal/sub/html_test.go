package sub

import (
	"crypto/sha256"
	"encoding/base64"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/html"
)

func TestRenderHTML_ActiveSelfContainedPage(t *testing.T) {
	t.Parallel()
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
		"FlClash · Android · macOS · Windows · Linux",
		`class="all-apps"`,
		`data-en="All apps (8)"`,
		`data-en="Recommended for iOS"`,
		`data-en="25% used · 75.00 GiB remaining"`,
		`data-en="30 days left"`,
		`id="detected-os-pill"`,
		`id="copy-status"`,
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	htmlOut, err := RenderHTMLAt(sampleActiveProfile(now), now)
	require.NoError(t, err)

	// Every localStorage access in the embedded script must be wrapped in try/catch
	// so sandboxed preview iframes (without allow-same-origin) never throw SecurityError.
	assert.Contains(t, htmlOut, `try{return window.localStorage.getItem(k);}catch(e){return null;}`)
	assert.Contains(t, htmlOut, `try{window.localStorage.setItem(k,v);}catch(e){}`)
	assert.Equal(t, 2, strings.Count(htmlPageJS, "localStorage"), "all localStorage reads/writes must route through safeGet/safeSet")
}

func assertCSPHashesMatch(t *testing.T, htmlOut, csp string) {
	t.Helper()
	require.NotContains(t, csp, "unsafe-inline")
	require.NotContains(t, csp, "unsafe-eval")

	styleRe := regexp.MustCompile(`(?s)<style>(.*?)</style>`)
	styleMatch := styleRe.FindStringSubmatch(htmlOut)
	require.Len(t, styleMatch, 2, "missing <style> block in HTML")
	styleSum := sha256.Sum256([]byte(styleMatch[1]))
	assert.Contains(t, csp, "style-src 'sha256-"+base64.StdEncoding.EncodeToString(styleSum[:])+"'")

	scriptRe := regexp.MustCompile(`(?s)<script>(.*?)</script>`)
	scriptMatch := scriptRe.FindStringSubmatch(htmlOut)
	require.Len(t, scriptMatch, 2, "missing <script> block in HTML")
	scriptSum := sha256.Sum256([]byte(scriptMatch[1]))
	assert.Contains(t, csp, "script-src 'sha256-"+base64.StdEncoding.EncodeToString(scriptSum[:])+"'")
}

func TestRenderHTML_DeepLinkEncodingAllMajorClients(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.ProfileTitle = "Waygate EU & RU <Edge>"
	p.SubscriptionURL = "https://sub.example.com/s/test_sub_token_00001?v=2&region=eu"

	htmlOut, csp, err := RenderHTMLWithCSP(p, now, "")
	require.NoError(t, err)
	assert.Equal(t, HTMLContentSecurityPolicy(), csp)
	require.NotContains(t, htmlOut, "ZgotmplZ")

	encodedURL := url.QueryEscape(p.SubscriptionURL)
	b64URL := base64.StdEncoding.EncodeToString([]byte(p.SubscriptionURL))
	encodedRemark := strings.ReplaceAll(url.QueryEscape(p.ProfileTitle), "+", "%20")
	// html/template escapes '&' as '&amp;' inside double-quoted href attributes.
	escapeAttr := func(raw string) string {
		return strings.ReplaceAll(raw, "&", "&amp;")
	}

	wantLinks := map[string]string{
		"Happ":         "happ://add/" + p.SubscriptionURL,
		"v2rayNG":      "v2rayng://install-sub?url=" + encodedURL,
		"v2rayTun":     "v2raytun://import/" + encodedURL,
		"Hiddify":      "hiddify://import/" + p.SubscriptionURL,
		"Streisand":    "streisand://import/" + p.SubscriptionURL,
		"Shadowrocket": "shadowrocket://add/sub://" + b64URL + "?remark=" + encodedRemark,
		"Clash":        "clash://install-config?url=" + encodedURL + "&name=" + encodedRemark,
		"sing-box":     "sing-box://import-remote-profile?url=" + encodedURL + "#" + encodedRemark,
	}
	for client, want := range wantLinks {
		assert.Containsf(t, htmlOut, `href="`+escapeAttr(want)+`"`, "missing properly encoded deep link for %s", client)
	}
	assert.Contains(t, htmlOut, "Clash Verge / Mihomo")
	assert.Contains(t, htmlOut, "FlClash")
	assert.NotContains(t, htmlOut, "remark=Waygate+EU", "Shadowrocket remark must use RFC 3986 %%20 encoding")
	assert.NotContains(t, htmlOut, "name=Waygate+EU", "Clash name must use RFC 3986 %%20 encoding")

	// Verify exact inline <style> and <script> SHA-256 hashes and zero inline event/style attributes.
	assertCSPHashesMatch(t, htmlOut, csp)
	inlineAttrRe := regexp.MustCompile(`(?i)\s(on[a-z]+|style)\s*=`)
	assert.NotRegexp(t, inlineAttrRe, htmlOut, "rendered HTML must not contain inline event handlers or style attributes")
	assert.NotContains(t, htmlPageJS, ".style.", "inline script must use CSS classes instead of inline style mutations")
	assert.Contains(t, htmlPageJS, `if(ok){mark();}`, "execCommand fallback must not mark success when it returns false")
	assert.Contains(t, htmlPageJS, `if(matched){detectedOSLabel=osNames[matched]||"";updateDetectedOSLabel();}`, "unknown UAs must keep #detected-os-pill hidden")
}

func TestRenderHTML_MirrorFallbackURLsAndXSSGuards(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.MirrorURLs = []string{
		"https://mirror1.example.com/s/test_sub_token_00001",
		"https://mirror2.example.com/s/test_sub_token_00001",
		p.SubscriptionURL, // duplicate of primary should be skipped
	}
	p.ActiveSubscriptionURL = "https://mirror1.example.com/s/test_sub_token_00001"
	p.ProfileTitle = `Waygate "><script>alert(1)</script>`
	p.OwnerDisplayName = `<img src=x onerror=alert(2)>`
	p.SubscriptionName = `Phone' onmouseover='alert(3)`

	htmlOut, csp, err := RenderHTMLWithCSP(p, now, "")
	require.NoError(t, err)
	assert.Equal(t, HTMLContentSecurityPolicy(), csp)

	// Escaped XSS payloads must never appear as raw markup or HTML attributes.
	assert.NotContains(t, htmlOut, `<script>alert(1)</script>`)
	assert.NotContains(t, htmlOut, `<img src=x`)
	assert.Contains(t, htmlOut, `&lt;script&gt;alert(1)&lt;/script&gt;`)
	assert.Contains(t, htmlOut, `Phone&#39; onmouseover=&#39;alert(3)`)
	doc, parseErr := html.Parse(strings.NewReader(htmlOut))
	require.NoError(t, parseErr)
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			for _, attr := range n.Attr {
				key := strings.ToLower(attr.Key)
				assert.Falsef(t, strings.HasPrefix(key, "on"), "unexpected event handler attr %q on <%s>", attr.Key, n.Data)
				assert.NotEqualf(t, "style", key, "unexpected inline style attr on <%s>", n.Data)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	// Mirror switcher bar + dedicated copyable fallback URL rows + mirror-scoped all-apps panels.
	assert.Contains(t, htmlOut, `data-initial-mirror-idx="1"`)
	assert.Contains(t, htmlOut, `data-en="Mirror fallback URLs"`)
	assert.Contains(t, htmlOut, `class="btn btn-sm mirror-copy-btn" type="button" data-copy-url="https://sub.example.com/s/test_sub_token_00001" aria-describedby="mirror-row-head-0"`)
	assert.Contains(t, htmlOut, `class="btn btn-sm mirror-copy-btn" type="button" data-copy-url="https://mirror1.example.com/s/test_sub_token_00001" aria-describedby="mirror-row-head-1"`)
	assert.Contains(t, htmlOut, `class="btn btn-sm mirror-copy-btn" type="button" data-copy-url="https://mirror2.example.com/s/test_sub_token_00001" aria-describedby="mirror-row-head-2"`)
	assert.Contains(t, htmlOut, `id="mirror-row-head-0"`)
	assert.Contains(t, htmlOut, `id="mirror-row-head-1"`)
	assert.Contains(t, htmlOut, `id="mirror-row-head-2"`)
	assert.Contains(t, htmlOut, `data-all-apps-panel="0"`)
	assert.Contains(t, htmlOut, `data-all-apps-panel="1"`)
	assert.Contains(t, htmlOut, `data-all-apps-panel="2"`)
	assert.Contains(t, htmlOut, `href="happ://add/https://mirror1.example.com/s/test_sub_token_00001"`)
	assert.Contains(t, htmlOut, `href="happ://add/https://mirror2.example.com/s/test_sub_token_00001"`)

	// Malicious mirror URLs must fail closed.
	for _, badMirror := range []string{
		`https://evil.example.com/s/tok" onclick="alert(1)`,
		`javascript:alert(1)`,
		`https://user:pass@mirror.example.com/s/test_sub_token_00001`,
		`https://mirror.example.com/s/tok<script>`,
	} {
		pBad := sampleActiveProfile(now)
		pBad.MirrorURLs = []string{badMirror}
		_, _, err := RenderHTMLWithCSP(pBad, now, "")
		require.ErrorIsf(t, err, ErrInvalidProfile, "unsafe mirror URL %q", badMirror)
	}

	// Inactive profiles must never leak mirror URLs or fallback copy rows.
	p.Status = StatusDisabled
	inactiveOut, _, err := RenderHTMLWithCSP(p, now, "")
	require.NoError(t, err)
	assert.NotContains(t, inactiveOut, "mirror1.example.com")
	assert.NotContains(t, inactiveOut, "mirror2.example.com")
	assert.NotContains(t, inactiveOut, `data-copy-url=`)
	assert.NotContains(t, inactiveOut, `class="mirror-fallbacks"`)
	assert.NotContains(t, inactiveOut, `class="all-apps"`)
	assert.NotContains(t, inactiveOut, `data-all-apps-panel=`)
}

func TestRenderHTML_TrafficLevelsExpiryCountdownAndRUPluralization(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	// Threshold levels, unlimited traffic, and huge int64 values (no multiplication overflow).
	cases := []struct {
		name      string
		used      int64
		limit     int64
		wantLevel string
		wantEN    string
		wantRU    string
	}{
		{"normal", 25, 100, "", "25% used · 75 B remaining", "Использовано 25% · осталось 75 B"},
		{"warn_80", 80, 100, "warn", "80% used · 20 B remaining", "Использовано 80% · осталось 20 B"},
		{"err_95", 95, 100, "err", "95% used · 5 B remaining", "Использовано 95% · осталось 5 B"},
		{"reached", 100, 100, "err", "Limit reached", "Лимит исчерпан"},
		{"unlimited", 50, 0, "", "No traffic cap", "Без ограничения"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			detailEN, lvlEN := summarizeTrafficDetail(tc.used, tc.limit, LangEN)
			detailRU, lvlRU := summarizeTrafficDetail(tc.used, tc.limit, LangRU)
			assert.Equal(t, tc.wantLevel, lvlEN)
			assert.Equal(t, tc.wantLevel, lvlRU)
			assert.Equal(t, tc.wantEN, detailEN)
			assert.Equal(t, tc.wantRU, detailRU)
		})
	}
	assert.Equal(t, 99, safePercent(math.MaxInt64-1, math.MaxInt64))
	assert.Equal(t, 50, safePercent(math.MaxInt64/2, math.MaxInt64))
	assert.Equal(t, 100, safePercent(math.MaxInt64, math.MaxInt64))

	// Expiry countdown pluralization in EN & RU.
	expCases := []struct {
		name   string
		offset time.Duration
		nilExp bool
		wantEN string
		wantRU string
	}{
		{"none", 0, true, "No expiration limit", "Без ограничения срока"},
		{"expired", -time.Minute, false, "Expired", "Срок истёк"},
		{"under_hour", 45 * time.Minute, false, "Less than 1 hour left", "Менее часа"},
		{"1_hour", time.Hour, false, "1 hour left", "Остался 1 час"},
		{"2_hours", 2 * time.Hour, false, "2 hours left", "Осталось 2 часа"},
		{"5_hours", 5 * time.Hour, false, "5 hours left", "Осталось 5 часов"},
		{"11_hours", 11 * time.Hour, false, "11 hours left", "Осталось 11 часов"},
		{"1_day", 24 * time.Hour, false, "1 day left", "Остался 1 день"},
		{"3_days", 3 * 24 * time.Hour, false, "3 days left", "Осталось 3 дня"},
		{"12_days", 12 * 24 * time.Hour, false, "12 days left", "Осталось 12 дней"},
		{"21_days", 21 * 24 * time.Hour, false, "21 days left", "Остался 21 день"},
		{"22_days", 22 * 24 * time.Hour, false, "22 days left", "Осталось 22 дня"},
		{"25_days", 25 * 24 * time.Hour, false, "25 days left", "Осталось 25 дней"},
		{"101_days", 101 * 24 * time.Hour, false, "101 days left", "Остался 101 день"},
		{"111_days", 111 * 24 * time.Hour, false, "111 days left", "Осталось 111 дней"},
	}
	for _, tc := range expCases {
		t.Run("exp_"+tc.name, func(t *testing.T) {
			var exp *time.Time
			if !tc.nilExp {
				v := now.Add(tc.offset)
				exp = &v
			}
			assert.Equal(t, tc.wantEN, formatExpiryCountdown(exp, now, LangEN))
			assert.Equal(t, tc.wantRU, formatExpiryCountdown(exp, now, LangRU))
		})
	}

	// Render full RU page with warn threshold, mirrors, and OS-aware JS hints.
	p := sampleActiveProfile(now)
	p.TrafficUsedBytes = 85 * 1024 * 1024 * 1024
	p.MirrorURLs = []string{"https://mirror1.example.com/s/test_sub_token_00001?a=1&b=2"}
	exp3 := now.Add(3 * 24 * time.Hour)
	p.ExpireAt = &exp3

	htmlRU, cspRU, err := RenderHTMLWithCSP(p, now, "ru-RU,ru;q=0.9")
	require.NoError(t, err)
	assert.Equal(t, HTMLContentSecurityPolicy(), cspRU)
	for _, want := range []string{
		`<html lang="ru"`,
		`data-level="warn"`,
		"Использовано 85% · осталось 15.00 GiB",
		"Осталось 3 дня",
		"Рекомендуется для iOS",
		"Добавить в Happ",
		"Все приложения (8)",
		"Резервные зеркала",
		"Ссылка подписки и QR-код",
		`aria-label="Сменить язык"`,
		`aria-label="Зеркала подписки"`,
		`aria-label="Платформы"`,
		`aria-label="Ссылка подписки"`,
		`data-copy-url="https://mirror1.example.com/s/test_sub_token_00001?a=1&amp;b=2"`,
		"navigator.maxTouchPoints",
		"touchPts>1",
		"detected-os-pill",
	} {
		assert.Contains(t, htmlRU, want)
	}
	assertCSPHashesMatch(t, htmlRU, cspRU)
}

func TestRenderHTML_EdgeCasesPromotedMirrorAndEmptyOSTab(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	t.Run("empty SubscriptionURL promotes first mirror cleanly", func(t *testing.T) {
		p := sampleActiveProfile(now)
		p.SubscriptionURL = ""
		p.MirrorURLs = []string{
			"https://mirror1.example.com/s/test_sub_token_00001",
			"https://mirror2.example.com/s/test_sub_token_00001",
		}
		htmlOut, csp, err := RenderHTMLWithCSP(p, now, "")
		require.NoError(t, err)
		assertCSPHashesMatch(t, htmlOut, csp)
		assert.Contains(t, htmlOut, `value="https://mirror1.example.com/s/test_sub_token_00001"`)
		assert.Contains(t, htmlOut, `data-copy-url="https://mirror2.example.com/s/test_sub_token_00001"`)
	})

	t.Run("OS tab with zero enabled apps omits contradictory setup steps", func(t *testing.T) {
		p := sampleActiveProfile(now)
		p.PageConfig = &PageConfig{EnabledApps: []string{AppV2RayNG}}
		htmlOut, _, err := RenderHTMLWithCSP(p, now, "")
		require.NoError(t, err)
		iosStart := strings.Index(htmlOut, `id="os-panel-ios"`)
		androidStart := strings.Index(htmlOut, `id="os-panel-android"`)
		require.Positive(t, iosStart)
		require.Greater(t, androidStart, iosStart)
		iosSection := htmlOut[iosStart:androidStart]
		assert.Contains(t, iosSection, "No client apps enabled for this platform. Copy the subscription link below.")
		assert.NotContains(t, iosSection, `<ol class="steps">`)
	})

	t.Run("OS tab with zero enabled apps and no SubscriptionURL drops 'below' copy", func(t *testing.T) {
		p := sampleActiveProfile(now)
		p.SubscriptionURL = ""
		p.PageConfig = &PageConfig{EnabledApps: []string{AppV2RayNG}}
		htmlOut, _, err := RenderHTMLWithCSP(p, now, "")
		require.NoError(t, err)
		assert.Contains(t, htmlOut, `>No client apps enabled for this platform.</p>`)
		assert.NotContains(t, htmlOut, "Copy the subscription link below.")
	})

	t.Run("empty SubscriptionURL still lists all enabled static app labels", func(t *testing.T) {
		p := sampleActiveProfile(now)
		p.SubscriptionURL = ""
		p.MirrorURLs = nil
		htmlOut, _, err := RenderHTMLWithCSP(p, now, "en")
		require.NoError(t, err)
		for _, label := range []string{"Happ", "Hiddify", "v2rayTun", "Streisand", "Clash Verge / Mihomo", "sing-box"} {
			assert.Contains(t, htmlOut, `<span class="app-static">`+label+`</span>`)
		}
	})

	t.Run("renders active device limit pill when HWID mode is enabled", func(t *testing.T) {
		p := sampleActiveProfile(now)
		p.MaxDevices = 3
		p.ActiveDevices = 2
		p.HWIDMode = "enforce"
		htmlEN, cspEN, err := RenderHTMLWithCSP(p, now, "en")
		require.NoError(t, err)
		assertCSPHashesMatch(t, htmlEN, cspEN)
		assert.Contains(t, htmlEN, `data-device-limit="true"`)
		assert.Contains(t, htmlEN, `Devices:</span> <strong>2 / 3</strong>`)

		htmlRU, _, err := RenderHTMLWithCSP(p, now, "ru")
		require.NoError(t, err)
		assert.Contains(t, htmlRU, `Устройства:</span> <strong>2 / 3</strong>`)

		p.HWIDMode = "off"
		htmlOff, _, err := RenderHTMLWithCSP(p, now, "en")
		require.NoError(t, err)
		assert.NotContains(t, htmlOff, `data-device-limit="true"`)
	})

	t.Run("query param ?lang= overrides Accept-Language", func(t *testing.T) {
		reqRU := httptest.NewRequest(http.MethodGet, "/s/tok?format=html&lang=ru", nil)
		reqRU.Header.Set("Accept-Language", "en-US,en;q=0.9")
		assert.Equal(t, LangRU, resolveHTMLRequestLang(reqRU))

		reqEN := httptest.NewRequest(http.MethodGet, "/s/tok?format=html&lang=en", nil)
		reqEN.Header.Set("Accept-Language", "ru-RU,ru;q=0.9")
		assert.Equal(t, LangEN, resolveHTMLRequestLang(reqEN))

		reqFallback := httptest.NewRequest(http.MethodGet, "/s/tok?format=html&lang=de", nil)
		reqFallback.Header.Set("Accept-Language", "ru-RU,ru;q=0.9")
		assert.Equal(t, "ru-RU,ru;q=0.9", resolveHTMLRequestLang(reqFallback))
	})
}
