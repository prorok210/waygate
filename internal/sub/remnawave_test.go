package sub

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidatePageConfig_DefaultsAndFailClosed(t *testing.T) {
	t.Parallel()
	cfg, err := ValidatePageConfig(PageConfig{})
	require.NoError(t, err)
	assert.Equal(t, LangEN, cfg.DefaultLang)
	assert.Equal(t, ThemeSystem, cfg.DefaultTheme)
	assert.Equal(t, AllSupportedApps(), cfg.EnabledApps)
	assert.False(t, cfg.CustomTemplateEnabled)

	// Custom valid PageConfig normalizes case/whitespace and deduplicates apps.
	custom, err := ValidatePageConfig(PageConfig{
		Title:        "  Edge Portal  ",
		Subtitle:     "  Fast access  ",
		SupportURL:   "tg://resolve?domain=waygate_support",
		Announcement: "  Scheduled maintenance  ",
		DefaultLang:  "RU",
		DefaultTheme: "Dark",
		EnabledApps:  []string{"HAPP", "hiddify", "happ", "clash"},
	})
	require.NoError(t, err)
	assert.Equal(t, "Edge Portal", custom.Title)
	assert.Equal(t, "Fast access", custom.Subtitle)
	assert.Equal(t, "tg://resolve?domain=waygate_support", custom.SupportURL)
	assert.Equal(t, "Scheduled maintenance", custom.Announcement)
	assert.Equal(t, LangRU, custom.DefaultLang)
	assert.Equal(t, ThemeDark, custom.DefaultTheme)
	assert.Equal(t, []string{AppHapp, AppHiddify, AppClash}, custom.EnabledApps)

	// Invalid cases fail closed.
	invalidCases := []struct {
		name string
		cfg  PageConfig
	}{
		{"bad_lang", PageConfig{DefaultLang: "fr"}},
		{"bad_theme", PageConfig{DefaultTheme: "midnight"}},
		{"bad_app", PageConfig{EnabledApps: []string{"happ", "unknown-app"}}},
		{"empty_app_entry", PageConfig{EnabledApps: []string{""}}},
		{"support_javascript", PageConfig{SupportURL: "javascript:alert(1)"}},
		{"support_data", PageConfig{SupportURL: "data:text/html,<script>alert(1)</script>"}},
		{"support_userinfo", PageConfig{SupportURL: "https://user:pass@support.example.com"}},
		{"support_quotes", PageConfig{SupportURL: `https://support.example.com/"onclick=alert(1)`}},
		{"support_control", PageConfig{SupportURL: "https://support.example.com/\nfoo"}},
		{"support_no_host", PageConfig{SupportURL: "tg:///resolve"}},
		{"title_control", PageConfig{Title: "Bad\x00Title"}},
		{"subtitle_control", PageConfig{Subtitle: "Bad\nSubtitle"}},
		{"announcement_control", PageConfig{Announcement: "Bad\r\nBanner"}},
		{"custom_enabled_empty", PageConfig{CustomTemplateEnabled: true, CustomTemplateHTML: ""}},
		{"custom_invalid_syntax", PageConfig{CustomTemplateEnabled: true, CustomTemplateHTML: "<html>{{.Title}</html>"}},
		{"custom_unknown_field", PageConfig{CustomTemplateEnabled: true, CustomTemplateHTML: "<html>{{.UnknownField}}</html>"}},
		{"custom_oversized", PageConfig{CustomTemplateEnabled: false, CustomTemplateHTML: strings.Repeat("a", MaxCustomTemplateBytes+1)}},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ValidatePageConfig(tc.cfg)
			require.ErrorIs(t, err, ErrInvalidPageConfig)
		})
	}
}

func TestRenderHTML_RemnawaveFeaturesAndLocalization(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.OwnerDisplayName = "Alice Vance"
	p.SubscriptionName = "iPhone 16 Pro"
	p.PageConfig = &PageConfig{
		Title:        "Waygate Edge",
		Subtitle:     "Zero-jargon portal",
		SupportURL:   "tg://resolve?domain=waygate_support",
		Announcement: "New node online & <ready>",
		DefaultLang:  LangEN,
		DefaultTheme: ThemeDark,
		EnabledApps:  []string{AppHapp, AppClash},
	}

	// 1. Default EN rendering with filtered apps, announcement escaping, metadata, OS tabs, JSON link.
	htmlEN, cspEN, err := RenderHTMLWithCSP(p, now, "")
	require.NoError(t, err)
	assert.Equal(t, HTMLContentSecurityPolicy(), cspEN)
	assert.Contains(t, htmlEN, `<html lang="en" data-theme="dark">`)
	assert.Contains(t, htmlEN, "Waygate Edge")
	assert.Contains(t, htmlEN, "Zero-jargon portal")
	assert.Contains(t, htmlEN, "Alice Vance")
	assert.Contains(t, htmlEN, "iPhone 16 Pro")
	assert.Contains(t, htmlEN, "New node online &amp; &lt;ready&gt;")
	assert.Contains(t, htmlEN, `href="tg://resolve?domain=waygate_support"`)
	assert.Contains(t, htmlEN, `href="?format=json"`)
	assert.Contains(t, htmlEN, `data-os="ios"`)
	assert.Contains(t, htmlEN, `data-os="android"`)
	assert.Contains(t, htmlEN, `data-os="macos"`)
	assert.Contains(t, htmlEN, `data-os="windows"`)
	assert.Contains(t, htmlEN, `data-os="linux"`)
	assert.Contains(t, htmlEN, "happ://add/")
	assert.Contains(t, htmlEN, "clash://install-config?url=")
	assert.NotContains(t, htmlEN, "v2rayng://")
	assert.NotContains(t, htmlEN, "v2raytun://")
	assert.NotContains(t, htmlEN, "hiddify://")
	assert.NotContains(t, htmlEN, "streisand://")
	assert.NotContains(t, htmlEN, "shadowrocket://")
	assert.NotContains(t, htmlEN, "sing-box://")
	assert.NotContains(t, htmlEN, "ZgotmplZ")
	assert.Contains(t, htmlEN, ">Install one of the recommended apps for iOS.</li>")
	assert.NotContains(t, htmlEN, ">1. ")

	// 2. Accept-Language: ru-RU switches server-rendered copy to Russian.
	htmlRU, _, err := RenderHTMLWithCSP(p, now, "fr-FR;q=0.9, ru-RU,ru;q=0.8, en;q=0.5")
	require.NoError(t, err)
	assert.Contains(t, htmlRU, `<html lang="ru" data-theme="dark">`)
	assert.Contains(t, htmlRU, "Быстрая настройка")
	assert.Contains(t, htmlRU, "Поддержка")
	assert.Contains(t, htmlRU, "Активна")
	assert.Contains(t, htmlRU, ">Установите одно из рекомендуемых приложений для iOS.</li>")
	assert.NotContains(t, htmlRU, ">1. ")

	// 3. Accept-Language fallback to PageConfig.DefaultLang when header has unsupported languages.
	p.PageConfig.DefaultLang = LangRU
	htmlFallbackRU, err := RenderHTMLForRequest(p, now, "de-DE,fr;q=0.8")
	require.NoError(t, err)
	assert.Contains(t, htmlFallbackRU, `<html lang="ru"`)

	// Explicit en in Accept-Language overrides DefaultLang=ru.
	htmlOverrideEN, err := RenderHTMLForRequest(p, now, "en-US,en;q=0.9")
	require.NoError(t, err)
	assert.Contains(t, htmlOverrideEN, `<html lang="en"`)
}

func TestCustomTemplate_CSPHashesValidationAndFailClosedInactive(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	customTpl := `<!DOCTYPE html>
<html lang="{{.Lang}}">
<head>
<title>{{.Title}}</title>
<STYLE>.card{color:#111}</STYLE>
</head>
<body>
<h1>{{.Title}}</h1>
{{if .IsActive}}
  <div id="sub">{{.SubscriptionURL}}</div>
  <div id="qr">{{.QRSVG}}</div>
  <a href="{{.Formats.JSON}}">JSON</a>
  {{range .DeepLinks}}<a href="{{.URL}}">{{.Name}}</a>{{end}}
  {{range .EndpointLabels}}<span>{{.}}</span>{{end}}
{{else}}
  <div id="notice">{{.InactiveNotice}}</div>
{{end}}
</body>
</html>`

	require.NoError(t, ValidateCustomTemplate(customTpl))

	// Active XSS / script / redirect / active-element payloads MUST be rejected fail-closed.
	for _, badTpl := range []string{
		`<html><body><Script>console.log("ok");</Script></body></html>`,
		`<html><body><img src=x onerror="alert(1)"></body></html>`,
		`<html><body><a href="javascript:alert(1)">click</a></body></html>`,
		`<html><body><a href="  java&#x09;script:alert(1)">click</a></body></html>`,
		`<html><head><meta http-equiv="refresh" content="0;url=https://evil.example.com"></head><body>hi</body></html>`,
		`<html><body><iframe src="https://evil.example.com"></iframe></body></html>`,
		`<html><body><object data="https://evil.example.com"></object></body></html>`,
		`<html><body><embed src="https://evil.example.com"></body></html>`,
		`<html><head><base href="https://evil.example.com/"></head><body>hi</body></html>`,
		`<html><body><form action="https://evil.example.com"><button>go</button></form></body></html>`,
		`<html><body><svg><foreignObject><script>alert(1)</script></foreignObject></svg></body></html>`,
		`<html><head><style>@import url("https://evil.example.com/x.css");</style></head><body>hi</body></html>`,
	} {
		require.ErrorIs(t, ValidateCustomTemplate(badTpl), ErrInvalidCustomTemplate, "expected rejection for %s", badTpl)
	}

	// Streaming limitWriter rejects template expansion bombs during Execute.
	bigBlock := strings.Repeat("A", 16*1024)
	expandBomb := `<html><body>{{range .DeepLinks}}` + strings.Repeat(bigBlock, 12) + `{{end}}</body></html>`
	require.LessOrEqual(t, len(expandBomb), MaxCustomTemplateBytes)
	require.ErrorIs(t, ValidateCustomTemplate(expandBomb), ErrInvalidCustomTemplate)

	p := sampleActiveProfile(now)
	p.PageConfig = &PageConfig{
		Title:                 "Custom Brand",
		CustomTemplateEnabled: true,
		CustomTemplateHTML:    customTpl,
	}

	// Active render emits dynamic strict CSP matching exact <style> hashes and strictly script-src 'none'.
	htmlOut, csp, err := RenderHTMLWithCSP(p, now, "")
	require.NoError(t, err)
	assert.Contains(t, htmlOut, "Custom Brand")
	assert.Contains(t, htmlOut, p.SubscriptionURL)
	assert.Contains(t, htmlOut, "<svg ")
	assert.Contains(t, htmlOut, `?format=json`)
	assert.NotContains(t, csp, "unsafe-inline")
	assert.NotContains(t, csp, "unsafe-eval")
	assert.Contains(t, csp, "img-src 'self' data:")
	assert.Contains(t, csp, "frame-ancestors 'none'")

	styleSum := sha256.Sum256([]byte(".card{color:#111}"))
	assert.Contains(t, csp, "style-src 'sha256-"+base64.StdEncoding.EncodeToString(styleSum[:])+"'")
	assert.Contains(t, csp, "script-src 'none'")

	// Template without <style> or <script> emits 'none' for both.
	plainTpl := `<html><body>{{if .IsActive}}{{.SubscriptionURL}}{{else}}{{.InactiveNotice}}{{end}}</body></html>`
	p.PageConfig.CustomTemplateHTML = plainTpl
	_, plainCSP, err := RenderHTMLWithCSP(p, now, "")
	require.NoError(t, err)
	assert.Contains(t, plainCSP, "style-src 'none'; script-src 'none';")

	// Fail-closed inactive: custom template referencing all fields MUST receive empty SubscriptionURL, QRSVG, DeepLinks, EndpointLabels, Formats!
	leakyTpl := `URL=[{{.SubscriptionURL}}];QR=[{{.QRSVG}}];FMT=[{{.Formats.VLESS}}|{{.Formats.JSON}}];DL=[{{len .DeepLinks}}];EP=[{{len .EndpointLabels}}];NOTICE=[{{.InactiveNotice}}]`
	pInactive := sampleActiveProfile(now)
	pInactive.Status = StatusDisabled
	pInactive.PageConfig = &PageConfig{
		CustomTemplateEnabled: true,
		CustomTemplateHTML:    leakyTpl,
	}
	inactiveOut, _, err := RenderHTMLWithCSP(pInactive, now, "")
	require.NoError(t, err)
	assert.Contains(t, inactiveOut, "URL=[];QR=[];FMT=[|];DL=[0];EP=[0];")
	assert.Contains(t, inactiveOut, "disabled")
	assert.NotContains(t, inactiveOut, pInactive.SubscriptionURL)
	assert.NotContains(t, inactiveOut, pInactive.VLESSUUID)

	// Preview helper uses RFC 5737 / example.com data.
	prevHTML, prevCSP, err := RenderPreviewHTML(PageConfig{
		Title:                 "Preview Title",
		CustomTemplateEnabled: true,
		CustomTemplateHTML:    customTpl,
	}, "")
	require.NoError(t, err)
	assert.Contains(t, prevHTML, "https://sub.example.com/sub/preview-token-example")
	assert.Contains(t, prevHTML, "Preview Title")
	assert.NotContains(t, prevCSP, "unsafe-inline")

	_, _, err = RenderPreviewHTML(PageConfig{}, "javascript:alert(1)")
	require.ErrorIs(t, err, ErrInvalidPageConfig)
}

func TestRenderJSON_ActiveAndInactive(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.OwnerDisplayName = "Alice Vance"
	p.SubscriptionName = "Laptop"
	p.PageConfig = &PageConfig{
		Title:        "Waygate JSON",
		Subtitle:     "Fast nodes",
		SupportURL:   "https://support.example.com",
		Announcement: "Welcome",
		DefaultLang:  LangRU,
		DefaultTheme: ThemeLight,
		EnabledApps:  []string{AppHapp, AppHiddify},
	}

	rawActive, err := RenderJSONAt(p, now)
	require.NoError(t, err)

	var activeMap map[string]any
	require.NoError(t, json.Unmarshal(rawActive, &activeMap))
	assert.Equal(t, "Waygate JSON", activeMap["title"])
	assert.Equal(t, "Fast nodes", activeMap["subtitle"])
	assert.Equal(t, "https://support.example.com", activeMap["support_url"])
	assert.Equal(t, "Welcome", activeMap["announcement"])
	assert.Equal(t, "alice", activeMap["username"])
	assert.Equal(t, "Alice Vance", activeMap["owner_display_name"])
	assert.Equal(t, "Laptop", activeMap["subscription_name"])
	assert.Equal(t, "active", activeMap["status"])
	assert.Equal(t, true, activeMap["is_active"])
	assert.Equal(t, p.SubscriptionURL, activeMap["subscription_url"])
	assert.Equal(t, "ru", activeMap["default_lang"])
	assert.Equal(t, "light", activeMap["default_theme"])
	assert.Contains(t, activeMap, "formats")
	assert.Contains(t, activeMap, "deep_links")
	assert.Equal(t, []any{"Relay 1", "Exit IPv6"}, activeMap["endpoints"])
	assert.NotContains(t, string(rawActive), p.VLESSUUID)
	assert.NotContains(t, string(rawActive), p.Endpoints[0].PublicKey)

	// Inactive profile omits subscription_url, formats, deep_links, endpoints.
	p.Status = StatusExpired
	rawInactive, err := RenderJSONAt(p, now)
	require.NoError(t, err)
	var inactiveMap map[string]any
	require.NoError(t, json.Unmarshal(rawInactive, &inactiveMap))
	assert.Equal(t, "expired", inactiveMap["status"])
	assert.Equal(t, false, inactiveMap["is_active"])
	assert.NotContains(t, inactiveMap, "subscription_url")
	assert.NotContains(t, inactiveMap, "formats")
	assert.NotContains(t, inactiveMap, "deep_links")
	assert.NotContains(t, inactiveMap, "endpoints")
}

func TestHandler_JSONAndDynamicConfigLiveReload(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.SubscriptionURL = ""
	pInactive := sampleActiveProfile(now)
	pInactive.SubToken = "inactive_json_tok_0001"
	pInactive.Status = StatusLimited

	prov := &stubProvider{
		profiles: map[string]*Profile{
			p.SubToken:         p,
			pInactive.SubToken: pInactive,
		},
	}

	var dynCfg atomic.Pointer[DynamicHandlerConfig]
	dynCfg.Store(&DynamicHandlerConfig{
		Prefix:  "/sub-live-1",
		BaseURL: "https://one.example.com",
		PageConfig: &PageConfig{
			Title:       "Live One",
			DefaultLang: LangEN,
		},
	})

	h, err := NewHandler("/sub-init", prov,
		WithClock(func() time.Time { return now }),
		WithDynamicConfig(func() DynamicHandlerConfig {
			return *dynCfg.Load()
		}),
	)
	require.NoError(t, err)

	// 1. Live prefix 1 works for JSON and HTML with Accept-Language + dynamic PageConfig.
	recJSON := httptest.NewRecorder()
	h.ServeHTTP(recJSON, httptest.NewRequest(http.MethodGet, "/sub-live-1/"+p.SubToken+"?format=json", nil))
	require.Equal(t, http.StatusOK, recJSON.Code)
	assert.Equal(t, "application/json; charset=utf-8", recJSON.Header().Get("Content-Type"))
	var doc map[string]any
	require.NoError(t, json.Unmarshal(recJSON.Body.Bytes(), &doc))
	assert.Equal(t, "Live One", doc["title"])
	assert.Equal(t, "https://one.example.com/sub-live-1/"+p.SubToken, doc["subscription_url"])

	// Inactive profile ?format=json returns 200 sanitized JSON without active fields.
	recInactiveJSON := httptest.NewRecorder()
	h.ServeHTTP(recInactiveJSON, httptest.NewRequest(http.MethodGet, "/sub-live-1/"+pInactive.SubToken+"?format=json", nil))
	require.Equal(t, http.StatusOK, recInactiveJSON.Code)
	var inactiveDoc map[string]any
	require.NoError(t, json.Unmarshal(recInactiveJSON.Body.Bytes(), &inactiveDoc))
	assert.Equal(t, false, inactiveDoc["is_active"])
	assert.NotContains(t, inactiveDoc, "subscription_url")
	assert.NotContains(t, inactiveDoc, "formats")
	assert.NotContains(t, inactiveDoc, "deep_links")
	assert.NotContains(t, inactiveDoc, "endpoints")

	// 2. Live update prefix, base URL, and custom template without restarting handler.
	dynCfg.Store(&DynamicHandlerConfig{
		Prefix:  "/sub-live-2",
		BaseURL: "https://two.example.com",
		PageConfig: &PageConfig{
			Title:                 "Live Two",
			CustomTemplateEnabled: true,
			CustomTemplateHTML:    `<html><head><style>b{color:red}</style></head><body>{{.Title}}|{{.SubscriptionURL}}</body></html>`,
		},
	})

	// Old prefix now returns 404.
	recOld := httptest.NewRecorder()
	h.ServeHTTP(recOld, httptest.NewRequest(http.MethodGet, "/sub-live-1/"+p.SubToken, nil))
	assert.Equal(t, http.StatusNotFound, recOld.Code)

	// New prefix renders custom template with dynamic CSP hash!
	recNew := httptest.NewRecorder()
	reqNew := httptest.NewRequest(http.MethodGet, "/sub-live-2/"+p.SubToken+"?format=html", nil)
	h.ServeHTTP(recNew, reqNew)
	require.Equal(t, http.StatusOK, recNew.Code)
	assert.Contains(t, recNew.Body.String(), "Live Two|https://two.example.com/sub-live-2/"+p.SubToken)
	styleSum := sha256.Sum256([]byte("b{color:red}"))
	assert.Contains(t, recNew.Header().Get("Content-Security-Policy"), "style-src 'sha256-"+base64.StdEncoding.EncodeToString(styleSum[:])+"'")

	// 3. Invalid dynamic Prefix fails closed before calling provider.
	beforeCalls := prov.calls.Load()
	dynCfg.Store(&DynamicHandlerConfig{
		Prefix: "/api",
	})
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, httptest.NewRequest(http.MethodGet, "/api/"+p.SubToken, nil))
	assert.Equal(t, http.StatusInternalServerError, recBad.Code)
	assert.Equal(t, beforeCalls, prov.calls.Load(), "invalid dynamic prefix must fail closed before calling provider")

	// 4. Invalid dynamic BaseURL fails closed before calling provider.
	dynCfg.Store(&DynamicHandlerConfig{
		Prefix:  "/sub-live-2",
		BaseURL: "ftp://sub.example.com",
	})
	recBadBase := httptest.NewRecorder()
	h.ServeHTTP(recBadBase, httptest.NewRequest(http.MethodGet, "/sub-live-2/"+p.SubToken, nil))
	assert.Equal(t, http.StatusInternalServerError, recBadBase.Code)
	assert.Equal(t, beforeCalls, prov.calls.Load(), "invalid dynamic base url must fail closed before calling provider")

	// 5. Nil WithDynamicConfig rejected cleanly.
	_, err = NewHandler("/sub-init", prov, WithDynamicConfig(nil))
	require.Error(t, err)

	// 6. Accept: application/json negotiates FormatJSON without breaking browser/VPN UA defaults.
	dynCfg.Store(&DynamicHandlerConfig{
		Prefix:  "/sub-live-2",
		BaseURL: "https://two.example.com",
	})
	reqAcceptJSON := httptest.NewRequest(http.MethodGet, "/sub-live-2/"+p.SubToken, nil)
	reqAcceptJSON.Header.Set("User-Agent", "curl/8.7.1")
	reqAcceptJSON.Header.Set("Accept", "application/json")
	recAcceptJSON := httptest.NewRecorder()
	h.ServeHTTP(recAcceptJSON, reqAcceptJSON)
	require.Equal(t, http.StatusOK, recAcceptJSON.Code)
	assert.Equal(t, "application/json; charset=utf-8", recAcceptJSON.Header().Get("Content-Type"))
}

func TestCustomHTMLSanitizerRejectsSVGAnimationLinkAndUnsafeSrcset(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	badTemplates := []struct {
		name string
		html string
	}{
		{"svg animate", `<html><body><svg><a href="https://example.com"><animate attributeName="href" to="javascript:alert(1)"/></a></svg></body></html>`},
		{"svg set", `<html><body><svg><set attributeName="href" to="javascript:alert(1)"/></svg></body></html>`},
		{"svg use", `<html><body><svg><use href="https://evil.example.com/sprite.svg#x"/></svg></body></html>`},
		{"link dns-prefetch", `<html><head><link rel="dns-prefetch" href="https://leak.example.com"/></head><body>ok</body></html>`},
		{"srcset javascript", `<html><body><img srcset="javascript:alert(1) 1x"/></body></html>`},
		{"srcset second candidate javascript", `<html><body><img srcset="https://example.com/a.png 1x, javascript:alert(1) 2x"/></body></html>`},
		{"srcset tab obfuscated javascript", `<html><body><img srcset="ja&#x09;vascript:alert(1) 1x"/></body></html>`},
		{"srcset data html", `<html><body><img srcset="data:text/html,<svg/> 1x"/></body></html>`},
	}
	for _, tc := range badTemplates {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateCustomTemplate(tc.html)
			require.ErrorIs(t, err, ErrInvalidCustomTemplate, "template %q must be rejected", tc.html)
		})
	}

	safeSrcset := `<html><body><img src="https://example.com/a.png" srcset="https://example.com/a.png 1x, https://example.com/b.png 2x" alt="logo"/></body></html>`
	require.NoError(t, ValidateCustomTemplate(safeSrcset))

	p := sampleActiveProfile(now)
	p.PageConfig = &PageConfig{
		CustomTemplateEnabled: true,
		CustomTemplateHTML:    safeSrcset,
	}
	out, csp, err := RenderHTMLWithCSP(p, now, "")
	require.NoError(t, err)
	assert.Contains(t, out, `srcset="https://example.com/a.png 1x, https://example.com/b.png 2x"`)
	assert.Contains(t, csp, "script-src 'none'")
}
