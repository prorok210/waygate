package sub

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubProvider struct {
	mu       sync.RWMutex
	profiles map[string]*Profile
	err      error
	calls    atomic.Int64
}

func (s *stubProvider) GetProfileByToken(_ context.Context, subToken string) (*Profile, error) {
	s.calls.Add(1)
	if s.err != nil {
		return nil, s.err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.profiles[subToken]
	if !ok {
		return nil, ErrNotFound
	}
	return p, nil
}

func TestValidatePrefix_FailClosed(t *testing.T) {
	t.Parallel()
	valid := map[string]string{
		"s":                "s",
		"/s":               "s",
		"sub-prefix_01":    "sub-prefix_01",
		"/sub-v1/clients":  "sub-v1/clients",
		"my_prefix/tier_1": "my_prefix/tier_1",
	}
	for in, want := range valid {
		got, err := ValidatePrefix(in)
		require.NoErrorf(t, err, "ValidatePrefix(%q)", in)
		assert.Equalf(t, want, got, "ValidatePrefix(%q)", in)
	}

	invalid := []string{
		"",
		"/",
		"//s",
		"s/",
		"/s/",
		"s//v1",
		".",
		"..",
		"s/../other",
		"/s/./other",
		"api",
		"/api",
		"/api/v1",
		"/API/v1",
		"/admin",
		"/admin/sub",
		"/agent",
		"/auth",
		"/login",
		"/healthz",
		"/metrics",
		"sub?x=1",
		"sub#frag",
		"sub%2e%2e",
		"sub space",
		"sub\nnewline",
		strings.Repeat("a", 65),
		strings.Repeat("a", 64) + "/" + strings.Repeat("b", 64),
	}
	for _, in := range invalid {
		_, err := ValidatePrefix(in)
		require.ErrorIsf(t, err, ErrInvalidPrefix, "ValidatePrefix(%q)", in)
	}

	_, err := NewHandler("/sub", nil)
	require.Error(t, err, "expected error when provider is nil")
	_, err = NewHandler("/sub", &stubProvider{}, WithBaseURL("ftp://sub.example.com"))
	require.Error(t, err, "expected error for invalid WithBaseURL scheme")
	_, err = NewHandler("/sub", &stubProvider{}, WithBaseURL("https://sub.example.com/extra"))
	require.Error(t, err, "expected error for WithBaseURL with path")
}

func TestHandler_FormatSelectionMatrix(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}

	h, err := NewHandler("/s", prov, WithClock(func() time.Time { return now }))
	require.NoError(t, err, "NewHandler")

	assertBase64VLESS := func(t *testing.T, body string) {
		t.Helper()
		raw, err := base64.StdEncoding.DecodeString(body)
		require.NoError(t, err, "base64 decode vless body")
		assert.Truef(t, strings.HasPrefix(string(raw), "vless://"), "expected vless:// prefix, got %q", string(raw))
	}

	cases := []struct {
		name       string
		query      string
		ua         string
		accept     string
		wantStatus int
		wantCT     string
		checkBody  func(*testing.T, string)
	}{
		{
			name:       "explicit_vless_overrides_browser",
			query:      "?format=vless",
			ua:         "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Chrome/130.0.0.0 Safari/537.36",
			accept:     "text/html,application/xhtml+xml",
			wantStatus: http.StatusOK,
			wantCT:     "text/plain; charset=utf-8",
			checkBody:  assertBase64VLESS,
		},
		{
			name:       "explicit_singbox_overrides_clash_ua",
			query:      "?format=singbox",
			ua:         "Clash/1.18.0",
			wantStatus: http.StatusOK,
			wantCT:     "application/json; charset=utf-8",
			checkBody: func(t *testing.T, body string) {
				var m map[string]any
				require.NoError(t, json.Unmarshal([]byte(body), &m), "invalid singbox JSON")
			},
		},
		{
			name:       "explicit_clash",
			query:      "?format=clash",
			ua:         "curl/8.0",
			wantStatus: http.StatusOK,
			wantCT:     "application/yaml; charset=utf-8",
			checkBody: func(t *testing.T, body string) {
				assert.Contains(t, body, "proxy-groups:")
			},
		},
		{
			name:       "explicit_html",
			query:      "?format=html",
			ua:         "sing-box/1.11.0",
			wantStatus: http.StatusOK,
			wantCT:     "text/html; charset=utf-8",
			checkBody: func(t *testing.T, body string) {
				assert.Contains(t, body, "<svg ")
			},
		},
		{
			name:       "auto_singbox_ua_xhttp_fallback_vless",
			ua:         "sing-box/1.11.0",
			wantStatus: http.StatusOK,
			wantCT:     "text/plain; charset=utf-8",
			checkBody:  assertBase64VLESS,
		},
		{
			name:       "auto_sfa_ua_xhttp_fallback_vless",
			ua:         "SFA/1.10.2 (Android)",
			wantStatus: http.StatusOK,
			wantCT:     "text/plain; charset=utf-8",
			checkBody:  assertBase64VLESS,
		},
		{
			name:       "auto_sfi_ua_xhttp_fallback_vless",
			ua:         "SFI/1.10.2 (iOS)",
			wantStatus: http.StatusOK,
			wantCT:     "text/plain; charset=utf-8",
			checkBody:  assertBase64VLESS,
		},
		{
			name:       "auto_clash_ua",
			ua:         "Clash/1.18.0",
			wantStatus: http.StatusOK,
			wantCT:     "application/yaml; charset=utf-8",
		},
		{
			name:       "auto_mihomo_ua",
			ua:         "Mihomo/1.18.9",
			wantStatus: http.StatusOK,
			wantCT:     "application/yaml; charset=utf-8",
		},
		{
			name:       "auto_stash_ua",
			ua:         "Stash/2.6.0",
			wantStatus: http.StatusOK,
			wantCT:     "application/yaml; charset=utf-8",
		},
		{
			name:       "auto_flclash_ua",
			ua:         "FlClash/0.8.7",
			wantStatus: http.StatusOK,
			wantCT:     "application/yaml; charset=utf-8",
		},
		{
			name:       "auto_meta_ua",
			ua:         "Meta/1.18.0",
			wantStatus: http.StatusOK,
			wantCT:     "application/yaml; charset=utf-8",
		},
		{
			name:       "auto_browser_html",
			ua:         "Mozilla/5.0 (X11; Linux x86_64; rv:131.0) Gecko/20100101 Firefox/131.0",
			accept:     "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
			wantStatus: http.StatusOK,
			wantCT:     "text/html; charset=utf-8",
		},
		{
			name:       "auto_hiddify_client_clash_with_html_accept",
			ua:         "HiddifyNext/2.0.5",
			accept:     "text/html, */*",
			wantStatus: http.StatusOK,
			wantCT:     "application/yaml; charset=utf-8",
			checkBody: func(t *testing.T, body string) {
				assert.Contains(t, body, "proxy-groups:")
				assert.Contains(t, body, "rules:")
			},
		},
		{
			name:       "auto_vpn_client_with_html_accept_still_vless",
			ua:         "Streisand/1.1.0",
			accept:     "text/html, */*",
			wantStatus: http.StatusOK,
			wantCT:     "text/plain; charset=utf-8",
		},
		{
			name:       "auto_happ_client_vless",
			ua:         "Happ/2.1.0",
			accept:     "text/html, */*",
			wantStatus: http.StatusOK,
			wantCT:     "text/plain; charset=utf-8",
		},
		{
			name:       "auto_v2rayng_client_vless",
			ua:         "v2rayNG/1.9.0",
			accept:     "*/*",
			wantStatus: http.StatusOK,
			wantCT:     "text/plain; charset=utf-8",
		},
		{
			name:       "auto_default_curl_vless",
			ua:         "curl/8.7.1",
			accept:     "*/*",
			wantStatus: http.StatusOK,
			wantCT:     "text/plain; charset=utf-8",
		},
		{
			name:       "auto_accept_html_q0_falls_back_vless",
			ua:         "Mozilla/5.0",
			accept:     "text/html;q=0, */*;q=0.8",
			wantStatus: http.StatusOK,
			wantCT:     "text/plain; charset=utf-8",
		},
		{
			name:       "invalid_format_unknown",
			query:      "?format=wireguard",
			wantStatus: http.StatusBadRequest,
			wantCT:     "text/plain; charset=utf-8",
		},
		{
			name:       "invalid_format_empty",
			query:      "?format=",
			wantStatus: http.StatusBadRequest,
			wantCT:     "text/plain; charset=utf-8",
		},
		{
			name:       "invalid_format_duplicate",
			query:      "?format=vless&format=clash",
			wantStatus: http.StatusBadRequest,
			wantCT:     "text/plain; charset=utf-8",
		},
		{
			name:       "invalid_singbox_compat_unknown",
			query:      "?format=singbox&singbox_compat=1.8",
			wantStatus: http.StatusBadRequest,
			wantCT:     "text/plain; charset=utf-8",
		},
		{
			name:       "invalid_singbox_compat_duplicate",
			query:      "?singbox_compat=1.11&singbox_compat=1.12",
			wantStatus: http.StatusBadRequest,
			wantCT:     "text/plain; charset=utf-8",
		},
		{
			name:       "invalid_format_malformed_query_escape",
			query:      "?format=vless%ZZ",
			wantStatus: http.StatusBadRequest,
			wantCT:     "text/plain; charset=utf-8",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			beforeCalls := prov.calls.Load()
			req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+tc.query, nil)
			if tc.ua != "" {
				req.Header.Set("User-Agent", tc.ua)
			}
			if tc.accept != "" {
				req.Header.Set("Accept", tc.accept)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			require.Equalf(t, tc.wantStatus, rec.Code, "body=%q", rec.Body.String())
			if tc.wantStatus == http.StatusBadRequest {
				assert.Equalf(t, beforeCalls, prov.calls.Load(), "invalid format %q must fail before calling provider", tc.query)
			}
			assert.Equal(t, tc.wantCT, rec.Header().Get("Content-Type"))
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
			assert.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))

			if tc.wantStatus == http.StatusOK {
				assert.Equal(t, SubscriptionUserinfo(p), rec.Header().Get("Subscription-Userinfo"))
				wantTitle := "base64:" + base64.StdEncoding.EncodeToString([]byte("Waygate Personal"))
				assert.Equal(t, wantTitle, rec.Header().Get("Profile-Title"))
				assert.Equal(t, "12", rec.Header().Get("Profile-Update-Interval"))
				if tc.wantCT == "text/html; charset=utf-8" {
					assert.Equal(t, HTMLContentSecurityPolicy(), rec.Header().Get("Content-Security-Policy"))
					assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
				}
				if tc.wantCT == "application/json; charset=utf-8" {
					assert.Equal(t, WarningSingBoxXHTTPUnsupported, rec.Header().Get(HeaderFormatWarning))
				} else {
					assert.Empty(t, rec.Header().Get(HeaderFormatWarning))
				}
			}

			if tc.checkBody != nil {
				tc.checkBody(t, rec.Body.String())
			}
		})
	}
}

func TestHandler_StatusEnforcementAllFormats(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)

	statuses := []struct {
		name   string
		mutate func(*Profile)
	}{
		{"disabled", func(p *Profile) { p.Status = StatusDisabled }},
		{"expired", func(p *Profile) { p.Status = StatusExpired }},
		{"expired_by_clock", func(p *Profile) { p.ExpireAt = &past }},
		{"limited", func(p *Profile) { p.Status = StatusLimited }},
		{"limited_by_bytes", func(p *Profile) { p.TrafficUsedBytes = p.TrafficLimitBytes }},
	}

	for _, st := range statuses {
		p := sampleActiveProfile(now)
		st.mutate(p)
		prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}
		h, err := NewHandler("/s", prov, WithClock(func() time.Time { return now }))
		require.NoError(t, err, "NewHandler")

		for _, format := range []string{"vless", "singbox", "clash"} {
			t.Run(st.name+"/"+format, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format="+format, nil)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)

				require.Equal(t, http.StatusForbidden, rec.Code)
				assert.NotEmpty(t, rec.Header().Get("Subscription-Userinfo"))
				body := rec.Body.String()
				for _, leak := range []string{p.SubToken, p.VLESSUUID, "198.51.100.10", "2001:db8::10", "relay.example.com", "vless://"} {
					assert.NotContainsf(t, body, leak, "403 response leaked %q", leak)
				}
			})
		}

		t.Run(st.name+"/html", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format=html", nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Code)
			body := rec.Body.String()
			for _, leak := range []string{"happ://", "v2rayng://", "hiddify://", "streisand://", "shadowrocket://", "198.51.100.10", "2001:db8::10", p.VLESSUUID, `role="img"`, `class="qr-box"`, `data-qr-format`} {
				assert.NotContainsf(t, body, leak, "blocked HTML response leaked %q", leak)
			}
			assert.Equal(t, 1, strings.Count(body, "<svg"), "blocked HTML must contain only the static BrandMark SVG")
		})
	}
}

func TestHandler_IsolationSecurityAndNoLeaks(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))

	h, err := NewHandler("/sub-v1", prov,
		WithClock(func() time.Time { return now }),
		WithBaseURL("https://sub.example.com"),
		WithLogger(logger),
	)
	require.NoError(t, err, "NewHandler")

	// 1. /healthz returns 200 {"status":"ok"}.
	t.Run("healthz_get_and_head", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		var out map[string]string
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		assert.Equal(t, "ok", out["status"])

		headRec := httptest.NewRecorder()
		h.ServeHTTP(headRec, httptest.NewRequest(http.MethodHead, "/healthz", nil))
		assert.Equal(t, http.StatusOK, headRec.Code)
		assert.Empty(t, headRec.Body.Bytes())
	})

	// 2. Admin routes & unknown paths -> 404, zero provider calls.
	unknownPaths := []string{
		"/",
		"/api/v1/users",
		"/api/v1/nodes",
		"/api/v1/auth/login",
		"/api/v1/alerts/mutes",
		"/api/v1/alerts/mutes/1",
		"/api/v1/alerts/webhook/security",
		"/api/v1/alerts/webhook/security/status",
		"/admin",
		"/agent/v1/health",
		"/sub-v1",
		"/sub-v1/",
		"/sub-v1/" + p.SubToken + "/extra",
		"/sub-v1/../healthz",
		"/sub-v1/../../etc/passwd",
		"//healthz",
	}
	for _, path := range unknownPaths {
		t.Run("404_"+path, func(t *testing.T) {
			before := prov.calls.Load()
			rec := httptest.NewRecorder()
			req := &http.Request{
				Method: http.MethodGet,
				URL:    &url.URL{Path: path},
				Header: make(http.Header),
			}
			h.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusNotFound, rec.Code)
			assert.Equal(t, before, prov.calls.Load(), "provider was called for forbidden/unknown path")
		})
	}

	// 2b. POST requests to admin webhook/mutes routes on sub listener must also return 404 with zero provider calls.
	for _, path := range []string{
		"/api/v1/alerts/webhook/security",
		"/api/v1/alerts/webhook/security/status",
		"/api/v1/alerts/mutes",
	} {
		t.Run("404_POST_"+path, func(t *testing.T) {
			before := prov.calls.Load()
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"event_type":"ssh_login","host":"edge-1"}`))
			req.Header.Set("Authorization", "Bearer sub-isolation-probe-secret")
			req.Header.Set("Content-Type", "application/json")
			h.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusNotFound, rec.Code)
			assert.Equal(t, before, prov.calls.Load(), "provider was called for POST admin path on sub listener")
		})
	}

	// 3. Encoded path traversal via RawPath -> 404, zero provider calls.
	encodedTraversals := []string{
		"/sub-v1/..%2Fapi%2Fv1%2Fusers",
		"/sub-v1/test_sub_token_00001%2Fextra",
		"/%2e%2e/healthz",
		"/sub-v1/test_sub_token_00001%00",
		"/sub-v1/test_sub_token_00001%5cfoo",
	}
	for _, rawPath := range encodedTraversals {
		t.Run("rawpath_"+rawPath, func(t *testing.T) {
			before := prov.calls.Load()
			rec := httptest.NewRecorder()
			req := &http.Request{
				Method: http.MethodGet,
				URL:    &url.URL{Path: "/sub-v1/test_sub_token_00001", RawPath: rawPath},
				Header: make(http.Header),
			}
			h.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusNotFound, rec.Code)
			assert.Equal(t, before, prov.calls.Load(), "provider was called for encoded traversal")
		})
	}

	// 4. Non-GET/HEAD methods -> 405 Method Not Allowed with Allow header.
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		for _, target := range []string{"/healthz", "/sub-v1/" + p.SubToken} {
			t.Run(method+"_"+target, func(t *testing.T) {
				before := prov.calls.Load()
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
				assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
				assert.Equal(t, "GET, HEAD", rec.Header().Get("Allow"))
				assert.Equal(t, before, prov.calls.Load(), "provider called on disallowed method")
			})
		}
	}

	// 5. Malformed sub_token rejected before calling provider and never echoed.
	badTokens := []string{
		"short_tok",
		strings.Repeat("a", 129),
		"token_with_dot.123456",
		"token_with_space 1234",
		"token_with$dollar1234",
	}
	for _, tok := range badTokens {
		t.Run("bad_token_"+tok[:8], func(t *testing.T) {
			before := prov.calls.Load()
			rec := httptest.NewRecorder()
			req := &http.Request{
				Method: http.MethodGet,
				URL:    &url.URL{Path: "/sub-v1/" + tok},
				Header: make(http.Header),
			}
			h.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusNotFound, rec.Code)
			assert.Equal(t, before, prov.calls.Load(), "provider called for invalid token format")
			assert.NotContains(t, rec.Body.String(), tok, "404 response echoed malformed token")
		})
	}

	// 6. Unknown valid-format token -> 404 without echoing token.
	t.Run("unknown_token_no_echo", func(t *testing.T) {
		unknownTok := "unknown_valid_token_99999"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sub-v1/"+unknownTok, nil))
		require.Equal(t, http.StatusNotFound, rec.Code)
		assert.NotContains(t, rec.Body.String(), unknownTok, "404 response echoed unknown token")
	})

	// 7. Provider internal error -> 500 without leaking error details or token to response or logs.
	t.Run("provider_internal_error_no_leak", func(t *testing.T) {
		logBuf.Reset()
		secretErrText := "sqlite_internal_secret_dsn_detail"
		errProv := &stubProvider{err: errors.New(secretErrText)}
		eh, err := NewHandler("/sub-v1", errProv, WithLogger(logger))
		require.NoError(t, err, "NewHandler")
		tok := "valid_token_internal_err_1"
		rec := httptest.NewRecorder()
		eh.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sub-v1/"+tok, nil))
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.NotContains(t, rec.Body.String(), secretErrText)
		assert.NotContains(t, rec.Body.String(), tok)
		logged := logBuf.String()
		assert.NotContains(t, logged, secretErrText)
		assert.NotContains(t, logged, tok)
	})

	// 8. HEAD on valid subscription returns headers + Content-Length and empty body.
	t.Run("head_subscription", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/sub-v1/"+p.SubToken+"?format=vless", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Body.Bytes())
		assert.NotEmpty(t, rec.Header().Get("Content-Length"))
		assert.NotEqual(t, "0", rec.Header().Get("Content-Length"))
		assert.NotEmpty(t, rec.Header().Get("Subscription-Userinfo"))
	})

	// 9. WithBaseURL populates SubscriptionURL without mutating provider's Profile, and ignores untrusted Host header.
	t.Run("base_url_used_not_host_header", func(t *testing.T) {
		pNoURL := sampleActiveProfile(now)
		pNoURL.SubscriptionURL = ""
		pNoURL.SubToken = "test_sub_token_00002"
		prov.mu.Lock()
		prov.profiles[pNoURL.SubToken] = pNoURL
		prov.mu.Unlock()

		req := httptest.NewRequest(http.MethodGet, "/sub-v1/"+pNoURL.SubToken+"?format=html", nil)
		req.Host = "evil-host.example.com"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "https://sub.example.com/sub-v1/"+pNoURL.SubToken)
		assert.NotContains(t, body, "evil-host.example.com")
		assert.Empty(t, pNoURL.SubscriptionURL, "handler mutated provider-owned Profile.SubscriptionURL")
	})
}

func TestHandler_ConcurrentAccessRaceFree(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.SubscriptionURL = ""
	prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}
	h, err := NewHandler("/s", prov,
		WithClock(func() time.Time { return now }),
		WithBaseURL("https://sub.example.com"),
	)
	require.NoError(t, err, "NewHandler")

	formats := []string{"vless", "singbox", "clash", "html"}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			f := formats[idx%len(formats)]
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format="+f, nil)
			h.ServeHTTP(rec, req)
			assert.Equalf(t, http.StatusOK, rec.Code, "concurrent request %d (%s)", idx, f)
		}(i)
	}
	wg.Wait()
}

func TestHandler_SingBoxXHTTPWarningAndStrictMode(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	xhttpProf := sampleActiveProfile(now)
	xhttpProf.SubToken = "xhttp_profile_token_0001"

	tcpProf := sampleActiveProfile(now)
	tcpProf.SubToken = "tcp_profile_token_000001"
	for i := range tcpProf.Endpoints {
		tcpProf.Endpoints[i].Transport = TransportTCP
	}

	visionProf := sampleActiveProfile(now)
	visionProf.SubToken = "vision_prof_token_000001"
	for i := range visionProf.Endpoints {
		visionProf.Endpoints[i].Transport = TransportVision
	}

	wsProf := sampleActiveProfile(now)
	wsProf.SubToken = "ws_profile_token_0000001"
	for i := range wsProf.Endpoints {
		wsProf.Endpoints[i].Transport = TransportWS
	}

	grpcProf := sampleActiveProfile(now)
	grpcProf.SubToken = "grpc_profile_token_00001"
	for i := range grpcProf.Endpoints {
		grpcProf.Endpoints[i].Transport = TransportGRPC
	}

	disabledProf := sampleActiveProfile(now)
	disabledProf.SubToken = "disabled_prof_token_0001"
	disabledProf.Status = StatusDisabled

	prov := &stubProvider{
		profiles: map[string]*Profile{
			xhttpProf.SubToken:    xhttpProf,
			tcpProf.SubToken:      tcpProf,
			visionProf.SubToken:   visionProf,
			wsProf.SubToken:       wsProf,
			grpcProf.SubToken:     grpcProf,
			disabledProf.SubToken: disabledProf,
		},
	}

	// Default (non-strict): explicit ?format=singbox on XHTTP-only serves valid sing-box 1.12 JSON
	// with XHTTP endpoints omitted (no silent rewrite to type="http") and warning header set.
	hDefault, err := NewHandler("/s", prov, WithClock(func() time.Time { return now }))
	require.NoError(t, err, "NewHandler(default)")

	recXHTTP := httptest.NewRecorder()
	hDefault.ServeHTTP(recXHTTP, httptest.NewRequest(http.MethodGet, "/s/"+xhttpProf.SubToken+"?format=singbox", nil))
	require.Equal(t, http.StatusOK, recXHTTP.Code)
	assert.Equal(t, WarningSingBoxXHTTPUnsupported, recXHTTP.Header().Get(HeaderFormatWarning))
	xhttpDoc := assertSingBox112Schema(t, recXHTTP.Body.Bytes())
	for _, item := range requireSubSlice(t, xhttpDoc["outbounds"]) {
		ob := requireSubMap(t, item)
		assert.NotEqual(t, "vless", ob["type"], "XHTTP endpoint must not be silently rewritten to type=http")
	}

	recTCP := httptest.NewRecorder()
	hDefault.ServeHTTP(recTCP, httptest.NewRequest(http.MethodGet, "/s/"+tcpProf.SubToken+"?format=singbox", nil))
	require.Equal(t, http.StatusOK, recTCP.Code)
	assert.Empty(t, recTCP.Header().Get(HeaderFormatWarning))
	assertSingBox112Schema(t, recTCP.Body.Bytes())

	// Strict mode: fails closed with 422 for explicit ?format=singbox on XHTTP profiles,
	// while auto-detected sing-box/SFA/SFI UAs without ?format= fall back to VLESS on XHTTP
	// profiles and receive sing-box 1.12 JSON on non-XHTTP (tcp/ws/grpc) profiles.
	hStrict, err := NewHandler("/s", prov,
		WithClock(func() time.Time { return now }),
		WithStrictSingBoxTransport(true),
	)
	require.NoError(t, err, "NewHandler(strict)")

	for _, tc := range []struct {
		name string
		ua   string
	}{
		{"curl_ua", "curl/8.7"},
		{"singbox_ua", "sing-box/1.12.0"},
		{"sfa_ua", "SFA/1.12.0 (Android)"},
	} {
		t.Run("strict_rejects_explicit_singbox_"+tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/s/"+xhttpProf.SubToken+"?format=singbox", nil)
			req.Header.Set("User-Agent", tc.ua)
			rec := httptest.NewRecorder()
			hStrict.ServeHTTP(rec, req)
			require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
			assert.Equal(t, WarningSingBoxXHTTPUnsupported, rec.Header().Get(HeaderFormatWarning))
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			body := rec.Body.String()
			for _, secret := range []string{xhttpProf.SubToken, xhttpProf.VLESSUUID, "198.51.100.10", "2001:db8::10"} {
				assert.NotContainsf(t, body, secret, "422 response leaked %q", secret)
			}
		})
	}

	// Auto-detected sing-box/SFA/SFI UAs without ?format= fall back to VLESS on XHTTP profiles
	// in both default and strict mode (avoiding wire-incompatible transport.type="http").
	for _, mode := range []struct {
		name    string
		handler http.Handler
	}{
		{"default", hDefault},
		{"strict", hStrict},
	} {
		for _, ua := range []string{"sing-box/1.12.0", "SFA/1.12.0 (Android)", "SFI/1.12.0 (iOS)"} {
			t.Run(mode.name+"_auto_xhttp_vless_fallback_"+ua[:3], func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, "/s/"+xhttpProf.SubToken, nil)
				req.Header.Set("User-Agent", ua)
				rec := httptest.NewRecorder()
				mode.handler.ServeHTTP(rec, req)
				require.Equalf(t, http.StatusOK, rec.Code, "body=%q", rec.Body.String())
				assert.Equal(t, "text/plain; charset=utf-8", rec.Header().Get("Content-Type"))
				assert.Empty(t, rec.Header().Get(HeaderFormatWarning))
				raw, err := base64.StdEncoding.DecodeString(rec.Body.String())
				require.NoError(t, err, "base64 decode VLESS fallback body")
				assert.Truef(t, strings.HasPrefix(string(raw), "vless://"), "expected vless:// prefix, got %q", string(raw))
			})
		}

		// Auto-detected sing-box/SFA/SFI UAs without ?format= receive sing-box 1.12 JSON
		// on non-XHTTP profiles (tcp, ws, grpc) without any warning header.
		for _, profTC := range []struct {
			name    string
			profile *Profile
			ua      string
		}{
			{"tcp", tcpProf, "sing-box/1.12.0"},
			{"vision", visionProf, "sing-box/1.12.0"},
			{"ws", wsProf, "SFA/1.12.0 (Android)"},
			{"grpc", grpcProf, "SFI/1.12.0 (iOS)"},
		} {
			t.Run(mode.name+"_auto_non_xhttp_singbox_"+profTC.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, "/s/"+profTC.profile.SubToken, nil)
				req.Header.Set("User-Agent", profTC.ua)
				rec := httptest.NewRecorder()
				mode.handler.ServeHTTP(rec, req)
				require.Equalf(t, http.StatusOK, rec.Code, "body=%q", rec.Body.String())
				assert.Equal(t, "application/json; charset=utf-8", rec.Header().Get("Content-Type"))
				assert.Empty(t, rec.Header().Get(HeaderFormatWarning))
				assertSingBox112Schema(t, rec.Body.Bytes())
			})
		}
	}

	// Strict mode still allows TCP/Vision sing-box (without warning) and VLESS/Clash/HTML for XHTTP profiles.
	for _, tok := range []string{tcpProf.SubToken, visionProf.SubToken} {
		recStrict := httptest.NewRecorder()
		hStrict.ServeHTTP(recStrict, httptest.NewRequest(http.MethodGet, "/s/"+tok+"?format=singbox", nil))
		require.Equal(t, http.StatusOK, recStrict.Code)
		assert.Empty(t, recStrict.Header().Get(HeaderFormatWarning))
		doc := assertSingBox112Schema(t, recStrict.Body.Bytes())
		for _, item := range requireSubSlice(t, doc["outbounds"]) {
			ob := requireSubMap(t, item)
			if ob["type"] == "vless" {
				assert.Equalf(t, "xtls-rprx-vision", ob["flow"], "singbox (%s) vless flow", tok)
				assert.NotContainsf(t, ob, "transport", "singbox (%s) vless must omit transport", tok)
			}
		}
	}

	for _, fmtName := range []string{"vless", "clash", "html"} {
		rec := httptest.NewRecorder()
		hStrict.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/s/"+xhttpProf.SubToken+"?format="+fmtName, nil))
		assert.Equalf(t, http.StatusOK, rec.Code, "strict mode format=%s", fmtName)
	}

	// Inactive profile still returns 403 before strict transport checks (no info leak).
	recInactive := httptest.NewRecorder()
	hStrict.ServeHTTP(recInactive, httptest.NewRequest(http.MethodGet, "/s/"+disabledProf.SubToken+"?format=singbox", nil))
	require.Equal(t, http.StatusForbidden, recInactive.Code)
	assert.Empty(t, recInactive.Header().Get(HeaderFormatWarning))

	// MED-01: Inactive 200 OK HTML and JSON emit X-Waygate-Token-Inactive: 1; active profiles do not.
	for _, fmtName := range []string{"html", "json"} {
		recInact := httptest.NewRecorder()
		hStrict.ServeHTTP(recInact, httptest.NewRequest(http.MethodGet, "/s/"+disabledProf.SubToken+"?format="+fmtName, nil))
		require.Equal(t, http.StatusOK, recInact.Code)
		assert.Equal(t, "1", recInact.Header().Get(HeaderTokenInactive), "inactive %s must emit %s", fmtName, HeaderTokenInactive)

		recAct := httptest.NewRecorder()
		hStrict.ServeHTTP(recAct, httptest.NewRequest(http.MethodGet, "/s/"+tcpProf.SubToken+"?format="+fmtName, nil))
		require.Equal(t, http.StatusOK, recAct.Code)
		assert.Empty(t, recAct.Header().Get(HeaderTokenInactive), "active %s must not emit %s", fmtName, HeaderTokenInactive)
	}
}

func TestResolveFormatForProfile(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	xhttpProf := sampleActiveProfile(now)

	tcpProf := sampleActiveProfile(now)
	for i := range tcpProf.Endpoints {
		tcpProf.Endpoints[i].Transport = TransportTCP
	}
	visionProf := sampleActiveProfile(now)
	for i := range visionProf.Endpoints {
		visionProf.Endpoints[i].Transport = TransportVision
	}

	for _, ua := range []string{"sing-box/1.12.0", "SFA/1.12.0 (Android)", "SFI/1.12.0 (iOS)", "SFM/1.12.0 (macOS)", "SFT/1.12.0 (tvOS)"} {
		req := httptest.NewRequest(http.MethodGet, "/s/tok", nil)
		req.Header.Set("User-Agent", ua)

		got, err := ResolveFormatForProfile(req, xhttpProf)
		require.NoErrorf(t, err, "ResolveFormatForProfile(ua=%q, xhttp)", ua)
		assert.Equal(t, FormatVLESS, got)

		got, err = ResolveFormatForProfile(req, tcpProf)
		require.NoErrorf(t, err, "ResolveFormatForProfile(ua=%q, tcp)", ua)
		assert.Equal(t, FormatSingBox, got)

		got, err = ResolveFormatForProfile(req, visionProf)
		require.NoErrorf(t, err, "ResolveFormatForProfile(ua=%q, vision)", ua)
		assert.Equal(t, FormatSingBox, got)

		mixedProf := sampleActiveProfile(now)
		mixedProf.Endpoints = append(mixedProf.Endpoints, tcpProf.Endpoints[0])
		got, err = ResolveFormatForProfile(req, mixedProf)
		require.NoErrorf(t, err, "ResolveFormatForProfile(ua=%q, mixed)", ua)
		assert.Equal(t, FormatSingBox, got)
	}

	// Explicit ?format=singbox overrides profile fallback.
	reqExplicit := httptest.NewRequest(http.MethodGet, "/s/tok?format=singbox", nil)
	reqExplicit.Header.Set("User-Agent", "sing-box/1.12.0")
	got, err := ResolveFormatForProfile(reqExplicit, xhttpProf)
	require.NoError(t, err)
	assert.Equal(t, FormatSingBox, got)

	// Invalid format still fails closed.
	reqBad := httptest.NewRequest(http.MethodGet, "/s/tok?format=invalid", nil)
	_, err = ResolveFormatForProfile(reqBad, xhttpProf)
	require.ErrorIs(t, err, ErrInvalidFormat)
}

func TestHandler_RefusesUntrustedHostWhenBaseURLUnconfigured(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.SubscriptionURL = ""
	prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}

	hTrusted, err := NewHandler("/sub", prov,
		WithClock(func() time.Time { return now }),
		WithTrustProxy(true),
	)
	require.NoError(t, err)

	// 1. Empty sub_base_url + no configured mirrors: untrusted Host MUST NEVER be reflected
	// into absolute token-bearing links, copy input, or QR codes (SEC-08 Host Header Injection).
	for _, host := range []string{"evil.example.com", "edge.example.com", "direct.example.com", "[2001:db8::10]:8443"} {
		for _, format := range []string{"html", "json"} {
			req := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format="+format, nil)
			req.RemoteAddr = "127.0.0.1:45678"
			req.Host = host
			req.Header.Set("X-Forwarded-Proto", "https")
			req.Header.Set("X-Forwarded-Host", "spoofed-xfh.example.com")
			rec := httptest.NewRecorder()
			hTrusted.ServeHTTP(rec, req)
			require.Equalf(t, http.StatusOK, rec.Code, "host=%q format=%s", host, format)
			assert.NotContainsf(t, rec.Body.String(), host, "untrusted host %q must never be reflected in %s", host, format)
			assert.NotContainsf(t, rec.Body.String(), "spoofed-xfh.example.com", "spoofed XFH must never be reflected")
			assert.NotContainsf(t, rec.Body.String(), `id="sub-url-input"`, "copy URL input must be omitted when baseURL is unconfigured")
			assert.NotContainsf(t, rec.Body.String(), `"subscription_url"`, "JSON subscription_url must be omitted when baseURL is unconfigured")
		}
	}

	// 2. Clearing BaseURL via WithDynamicConfig overrides static startup WithBaseURL and still refuses untrusted Host.
	hDynamicClear, err := NewHandler("/sub", prov,
		WithClock(func() time.Time { return now }),
		WithBaseURL("https://static-startup.example.com"),
		WithTrustProxy(true),
		WithDynamicConfig(func() DynamicHandlerConfig {
			return DynamicHandlerConfig{
				BaseURL: "",
				Prefix:  "sub",
			}
		}),
	)
	require.NoError(t, err)

	reqCleared := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=html", nil)
	reqCleared.RemoteAddr = "127.0.0.1:45679"
	reqCleared.Host = "evil-derived.example.com"
	reqCleared.Header.Set("X-Forwarded-Proto", "https")
	recCleared := httptest.NewRecorder()
	hDynamicClear.ServeHTTP(recCleared, reqCleared)
	require.Equal(t, http.StatusOK, recCleared.Code)
	assert.NotContains(t, recCleared.Body.String(), "evil-derived.example.com")
	assert.NotContains(t, recCleared.Body.String(), "static-startup.example.com")
	assert.NotContains(t, recCleared.Body.String(), `id="sub-url-input"`)

	// 3. Empty sub_base_url WITH configured mirror allowlist: matching mirror origin is adopted,
	//    while any non-allowlisted Host (even via trusted proxy) is strictly refused.
	hWithMirrors, err := NewHandler("/sub", prov,
		WithClock(func() time.Time { return now }),
		WithMirrorURLs([]string{"https://edge.example.com"}),
		WithTrustProxy(true),
		WithTrustedProxies([]netip.Prefix{netip.MustParsePrefix("10.250.0.0/24")}),
	)
	require.NoError(t, err)

	reqAllowed := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=html", nil)
	reqAllowed.RemoteAddr = "10.250.0.5:45684"
	reqAllowed.Host = "edge.example.com"
	reqAllowed.Header.Set("X-Forwarded-Proto", "https")
	recAllowed := httptest.NewRecorder()
	hWithMirrors.ServeHTTP(recAllowed, reqAllowed)
	require.Equal(t, http.StatusOK, recAllowed.Code)
	assert.Contains(t, recAllowed.Body.String(), "https://edge.example.com/sub/"+p.SubToken)

	reqRogue := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=html", nil)
	reqRogue.RemoteAddr = "10.250.0.5:45685"
	reqRogue.Host = "attacker.example.com"
	reqRogue.Header.Set("X-Forwarded-Proto", "https")
	recRogue := httptest.NewRecorder()
	hWithMirrors.ServeHTTP(recRogue, reqRogue)
	require.Equal(t, http.StatusOK, recRogue.Code)
	assert.NotContains(t, recRogue.Body.String(), "attacker.example.com")

	reqRogueJSON := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=json", nil)
	reqRogueJSON.RemoteAddr = "10.250.0.5:45686"
	reqRogueJSON.Host = "attacker.example.com"
	reqRogueJSON.Header.Set("X-Forwarded-Proto", "https")
	recRogueJSON := httptest.NewRecorder()
	hWithMirrors.ServeHTTP(recRogueJSON, reqRogueJSON)
	require.Equal(t, http.StatusOK, recRogueJSON.Code)
	var roguePayload JSONPayload
	require.NoError(t, json.Unmarshal(recRogueJSON.Body.Bytes(), &roguePayload))
	assert.Empty(t, roguePayload.SubscriptionURL, "untrusted Host must not populate SubscriptionURL")
	assert.Equal(t, []string{"https://edge.example.com/sub/" + p.SubToken}, roguePayload.MirrorURLs)

	// 4. Unit checks on deriveRequestBaseURL trusted-proxy/proto/IPv6/malformed parsing.
	reqMultiHdr := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken, nil)
	reqMultiHdr.RemoteAddr = "127.0.0.1:45681"
	reqMultiHdr.Host = "real-edge.example.com:8443"
	reqMultiHdr.Header.Add("X-Forwarded-Proto", "")
	reqMultiHdr.Header.Add("X-Forwarded-Proto", "http")
	reqMultiHdr.Header.Add("X-Forwarded-Proto", "http, https")
	assert.Equal(t, "https://real-edge.example.com:8443", deriveRequestBaseURL(reqMultiHdr, true))
	assert.Equal(t, "http://real-edge.example.com:8443", deriveRequestBaseURL(reqMultiHdr, false))

	reqIPv6 := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken, nil)
	reqIPv6.RemoteAddr = "127.0.0.1:45682"
	reqIPv6.Host = "[2001:db8::10]:8443"
	reqIPv6.Header.Set("X-Forwarded-Proto", "https")
	assert.Equal(t, "https://[2001:db8::10]:8443", deriveRequestBaseURL(reqIPv6, true))

	// 5. Crafted Host values fail closed (HTTP 200 with SubscriptionURL omitted, never 500 or injection).
	craftedHosts := []string{
		"a'b.example.com",
		`a"b.example.com`,
		"a<b.example.com",
		"a>b.example.com",
		"a`b.example.com",
		"a.example.com&x=1",
		"a.example.com;x=1",
		"a.example.com:99999",
		"a.example.com:0",
		"a.example.com:0443",
		"a.example.com:",
		"a.example.com.",
		"a.example.com///",
		"[fe80::1%25eth0]",
		"[fe80::1%2525eth0]",
		"evil\u202e.example.com",
	}
	for _, crafted := range craftedHosts {
		for _, format := range []string{"html", "json"} {
			reqCrafted := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format="+format, nil)
			reqCrafted.RemoteAddr = "127.0.0.1:45683"
			reqCrafted.Host = crafted
			reqCrafted.Header.Set("X-Forwarded-Proto", "https")
			recCrafted := httptest.NewRecorder()
			hTrusted.ServeHTTP(recCrafted, reqCrafted)
			require.Equalf(t, http.StatusOK, recCrafted.Code, "crafted=%q format=%s", crafted, format)
			assert.NotContainsf(t, recCrafted.Body.String(), `id="sub-url-input"`, "crafted=%q format=%s", crafted, format)
			assert.NotContainsf(t, recCrafted.Body.String(), `"subscription_url"`, "crafted=%q format=%s", crafted, format)
		}
	}
}

func TestHandler_RejectsSSEStreamRoute(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}
	h, err := NewHandler("/sub", prov, WithClock(func() time.Time { return now }))
	require.NoError(t, err)

	for _, path := range []string{"/api/v1/events/stream", "/sub/api/v1/events/stream"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		assert.Equalf(t, http.StatusNotFound, rec.Code, "path=%s", path)
	}
}

func TestHandler_FormatXrayClientJSON(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	pInactive := sampleActiveProfile(now)
	pInactive.SubToken = "inactive_xray_tok_0001"
	pInactive.Status = StatusDisabled

	prov := &stubProvider{
		profiles: map[string]*Profile{
			p.SubToken:         p,
			pInactive.SubToken: pInactive,
		},
	}
	h, err := NewHandler("/sub", prov, WithClock(func() time.Time { return now }))
	require.NoError(t, err)

	for _, q := range []string{"?format=xray", "?format=xray-json"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+q, nil))
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "application/json; charset=utf-8", rec.Header().Get("Content-Type"))

		var doc map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &doc))
		assert.Contains(t, doc, "inbounds")
		assert.Contains(t, doc, "outbounds")
		assert.Contains(t, doc, "routing")
		assert.Contains(t, doc, "dns")
	}

	// Inactive profile fails closed with 403 and no secrets leaked.
	recDis := httptest.NewRecorder()
	h.ServeHTTP(recDis, httptest.NewRequest(http.MethodGet, "/sub/"+pInactive.SubToken+"?format=xray", nil))
	require.Equal(t, http.StatusForbidden, recDis.Code)
	assert.NotContains(t, recDis.Body.String(), pInactive.VLESSUUID)
	assert.NotContains(t, recDis.Body.String(), "198.51.100.10")
}

func TestHandler_MirrorsHTMLJSONAndProxyPreselection(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.SubscriptionURL = ""
	pInactive := sampleActiveProfile(now)
	pInactive.SubToken = "inactive_mirror_tok_0001"
	pInactive.Status = StatusDisabled

	prov := &stubProvider{
		profiles: map[string]*Profile{
			p.SubToken:         p,
			pInactive.SubToken: pInactive,
		},
	}

	trusted := []netip.Prefix{netip.MustParsePrefix("10.250.0.0/24")}
	h, err := NewHandler("/sub", prov,
		WithClock(func() time.Time { return now }),
		WithBaseURL("https://sub.example.com"),
		WithMirrorURLs([]string{"https://sub-ru.example.com", "https://sub-backup.example.com"}),
		WithTrustProxy(true),
		WithTrustedProxies(trusted),
	)
	require.NoError(t, err)

	// 1. HTML via primary host renders primary + mirror switcher, QR panels, and strict CSP.
	reqPrimary := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=html", nil)
	reqPrimary.RemoteAddr = "198.51.100.50:12345"
	reqPrimary.Host = "sub.example.com"
	recPrimary := httptest.NewRecorder()
	h.ServeHTTP(recPrimary, reqPrimary)
	require.Equal(t, http.StatusOK, recPrimary.Code)
	assert.Equal(t, HTMLContentSecurityPolicy(), recPrimary.Header().Get("Content-Security-Policy"))
	body := recPrimary.Body.String()
	assert.Contains(t, body, `data-initial-mirror-idx="0"`)
	assert.Contains(t, body, `value="https://sub.example.com/sub/`+p.SubToken+`"`)
	assert.Contains(t, body, `data-mirror-url="https://sub-ru.example.com/sub/`+p.SubToken+`"`)
	assert.Contains(t, body, `data-mirror-url="https://sub-backup.example.com/sub/`+p.SubToken+`"`)
	assert.Contains(t, body, `data-qr-panel="0"`)
	assert.Contains(t, body, `data-qr-panel="1"`)
	assert.Contains(t, body, `data-os-apps-panel="0"`)
	assert.Contains(t, body, `data-os-apps-panel="1"`)
	assert.Contains(t, body, `href="happ://add/https://sub.example.com/sub/`+p.SubToken+`"`)
	assert.Contains(t, body, `href="happ://add/https://sub-ru.example.com/sub/`+p.SubToken+`"`)
	assert.Contains(t, body, `id="set-default-mirror-btn"`)

	// 2. HTML arriving via trusted RU mirror reverse-proxy pre-selects that mirror (idx=1),
	// including when Host carries the default HTTPS :443 port or when upstream Host is internal
	// and trusted proxy sends X-Forwarded-Host.
	for _, tc := range []struct {
		name string
		host string
		xfh  string
	}{
		{name: "bare_host", host: "sub-ru.example.com"},
		{name: "default_port_443", host: "sub-ru.example.com:443"},
		{name: "internal_host_with_trusted_xfh", host: "10.250.0.1:8091", xfh: "sub-ru.example.com"},
	} {
		reqMirror := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=html", nil)
		reqMirror.RemoteAddr = "10.250.0.2:54321"
		reqMirror.Host = tc.host
		reqMirror.Header.Set("X-Forwarded-Proto", "https")
		if tc.xfh != "" {
			reqMirror.Header.Set("X-Forwarded-Host", tc.xfh)
		}
		recMirror := httptest.NewRecorder()
		h.ServeHTTP(recMirror, reqMirror)
		require.Equalf(t, http.StatusOK, recMirror.Code, tc.name)
		mirrorBody := recMirror.Body.String()
		assert.Containsf(t, mirrorBody, `data-initial-mirror-idx="1"`, tc.name)
		assert.Containsf(t, mirrorBody, `value="https://sub-ru.example.com/sub/`+p.SubToken+`"`, tc.name)
	}

	// 2b. Primary Host + spoofed X-Forwarded-Host stays on primary (idx=0); untrusted peer X-Forwarded-Host ignored.
	reqPrimaryXFH := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=html", nil)
	reqPrimaryXFH.RemoteAddr = "10.250.0.2:54325"
	reqPrimaryXFH.Host = "sub.example.com"
	reqPrimaryXFH.Header.Set("X-Forwarded-Proto", "https")
	reqPrimaryXFH.Header.Set("X-Forwarded-Host", "sub-ru.example.com")
	recPrimaryXFH := httptest.NewRecorder()
	h.ServeHTTP(recPrimaryXFH, reqPrimaryXFH)
	require.Equal(t, http.StatusOK, recPrimaryXFH.Code)
	assert.Contains(t, recPrimaryXFH.Body.String(), `data-initial-mirror-idx="0"`)

	reqUntrustedXFH := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=html", nil)
	reqUntrustedXFH.RemoteAddr = "198.51.100.77:54326"
	reqUntrustedXFH.Host = "10.250.0.1:8091"
	reqUntrustedXFH.Header.Set("X-Forwarded-Proto", "https")
	reqUntrustedXFH.Header.Set("X-Forwarded-Host", "sub-ru.example.com")
	recUntrustedXFH := httptest.NewRecorder()
	h.ServeHTTP(recUntrustedXFH, reqUntrustedXFH)
	require.Equal(t, http.StatusOK, recUntrustedXFH.Code)
	assert.Contains(t, recUntrustedXFH.Body.String(), `data-initial-mirror-idx="0"`)

	// 3. Spoofed Host not in configured mirrors never becomes active or leaks into HTML.
	reqSpoof := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=html", nil)
	reqSpoof.RemoteAddr = "10.250.0.2:54322"
	reqSpoof.Host = "evil.example.com"
	reqSpoof.Header.Set("X-Forwarded-Proto", "https")
	recSpoof := httptest.NewRecorder()
	h.ServeHTTP(recSpoof, reqSpoof)
	require.Equal(t, http.StatusOK, recSpoof.Code)
	assert.Contains(t, recSpoof.Body.String(), `data-initial-mirror-idx="0"`)
	assert.NotContains(t, recSpoof.Body.String(), "evil.example.com")

	// 4. ?format=json exposes mirror_urls and mirrors with deep_links for active profile.
	recJSON := httptest.NewRecorder()
	h.ServeHTTP(recJSON, httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=json", nil))
	require.Equal(t, http.StatusOK, recJSON.Code)
	var payload JSONPayload
	require.NoError(t, json.Unmarshal(recJSON.Body.Bytes(), &payload))
	assert.Equal(t, "https://sub.example.com/sub/"+p.SubToken, payload.SubscriptionURL)
	assert.Equal(t, []string{
		"https://sub-ru.example.com/sub/" + p.SubToken,
		"https://sub-backup.example.com/sub/" + p.SubToken,
	}, payload.MirrorURLs)
	require.Len(t, payload.Mirrors, 2)
	assert.Equal(t, "https://sub-ru.example.com/sub/"+p.SubToken, payload.Mirrors[0].URL)
	assert.NotEmpty(t, payload.Mirrors[0].DeepLinks)

	// 5. Inactive profile omits mirror_urls / mirrors in both HTML and JSON fail-closed.
	recInactiveHTML := httptest.NewRecorder()
	h.ServeHTTP(recInactiveHTML, httptest.NewRequest(http.MethodGet, "/sub/"+pInactive.SubToken+"?format=html", nil))
	require.Equal(t, http.StatusOK, recInactiveHTML.Code)
	assert.NotContains(t, recInactiveHTML.Body.String(), "sub-ru.example.com")
	assert.NotContains(t, recInactiveHTML.Body.String(), `class="mirror-bar"`)
	assert.NotContains(t, recInactiveHTML.Body.String(), `data-mirror-url="`)

	recInactiveJSON := httptest.NewRecorder()
	h.ServeHTTP(recInactiveJSON, httptest.NewRequest(http.MethodGet, "/sub/"+pInactive.SubToken+"?format=json", nil))
	require.Equal(t, http.StatusOK, recInactiveJSON.Code)
	var inactivePayload JSONPayload
	require.NoError(t, json.Unmarshal(recInactiveJSON.Body.Bytes(), &inactivePayload))
	assert.Empty(t, inactivePayload.SubscriptionURL)
	assert.Empty(t, inactivePayload.MirrorURLs)
	assert.Empty(t, inactivePayload.Mirrors)

	// 6. Auto-detect base URL (empty sub_base_url) + configured mirrors when requested
	// through one of the mirrors deduplicates that mirror cleanly in HTML and JSON.
	hAuto, err := NewHandler("/sub", prov,
		WithClock(func() time.Time { return now }),
		WithMirrorURLs([]string{"https://sub-ru.example.com", "https://sub-backup.example.com"}),
		WithTrustProxy(true),
		WithTrustedProxies(trusted),
	)
	require.NoError(t, err)

	reqAutoHTML := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=html", nil)
	reqAutoHTML.RemoteAddr = "10.250.0.2:54330"
	reqAutoHTML.Host = "sub-ru.example.com"
	reqAutoHTML.Header.Set("X-Forwarded-Proto", "https")
	recAutoHTML := httptest.NewRecorder()
	hAuto.ServeHTTP(recAutoHTML, reqAutoHTML)
	require.Equal(t, http.StatusOK, recAutoHTML.Code)
	autoBody := recAutoHTML.Body.String()
	assert.Equal(t, 1, strings.Count(autoBody, `data-mirror-url="https://sub-ru.example.com/sub/`+p.SubToken+`"`))
	assert.Equal(t, 1, strings.Count(autoBody, `data-mirror-url="https://sub-backup.example.com/sub/`+p.SubToken+`"`))

	reqAutoJSON := httptest.NewRequest(http.MethodGet, "/sub/"+p.SubToken+"?format=json", nil)
	reqAutoJSON.RemoteAddr = "10.250.0.2:54331"
	reqAutoJSON.Host = "sub-ru.example.com"
	reqAutoJSON.Header.Set("X-Forwarded-Proto", "https")
	recAutoJSON := httptest.NewRecorder()
	hAuto.ServeHTTP(recAutoJSON, reqAutoJSON)
	require.Equal(t, http.StatusOK, recAutoJSON.Code)
	var autoPayload JSONPayload
	require.NoError(t, json.Unmarshal(recAutoJSON.Body.Bytes(), &autoPayload))
	assert.Equal(t, "https://sub-ru.example.com/sub/"+p.SubToken, autoPayload.SubscriptionURL)
	assert.Equal(t, []string{"https://sub-backup.example.com/sub/" + p.SubToken}, autoPayload.MirrorURLs)
}
