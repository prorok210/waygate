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
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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
	valid := map[string]string{
		"s":                "s",
		"/s":               "s",
		"sub-prefix_01":    "sub-prefix_01",
		"/sub-v1/clients":  "sub-v1/clients",
		"my_prefix/tier_1": "my_prefix/tier_1",
	}
	for in, want := range valid {
		got, err := ValidatePrefix(in)
		if err != nil {
			t.Errorf("ValidatePrefix(%q) unexpected error: %v", in, err)
		}
		if got != want {
			t.Errorf("ValidatePrefix(%q) = %q, want %q", in, got, want)
		}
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
		if got, err := ValidatePrefix(in); !errors.Is(err, ErrInvalidPrefix) {
			t.Errorf("ValidatePrefix(%q) = (%q, %v), want ErrInvalidPrefix", in, got, err)
		}
	}

	if _, err := NewHandler("/sub", nil); err == nil {
		t.Fatal("expected error when provider is nil")
	}
	if _, err := NewHandler("/sub", &stubProvider{}, WithBaseURL("ftp://sub.example.com")); err == nil {
		t.Fatal("expected error for invalid WithBaseURL scheme")
	}
	if _, err := NewHandler("/sub", &stubProvider{}, WithBaseURL("https://sub.example.com/extra")); err == nil {
		t.Fatal("expected error for WithBaseURL with path")
	}
}

func TestHandler_FormatSelectionMatrix(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}

	h, err := NewHandler("/s", prov, WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("NewHandler failed: %v", err)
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
			checkBody: func(t *testing.T, body string) {
				raw, err := base64.StdEncoding.DecodeString(body)
				if err != nil || !strings.HasPrefix(string(raw), "vless://") {
					t.Errorf("expected base64 vless body, got %q (err=%v)", body, err)
				}
			},
		},
		{
			name:       "explicit_singbox_overrides_clash_ua",
			query:      "?format=singbox",
			ua:         "Clash/1.18.0",
			wantStatus: http.StatusOK,
			wantCT:     "application/json; charset=utf-8",
			checkBody: func(t *testing.T, body string) {
				var m map[string]any
				if err := json.Unmarshal([]byte(body), &m); err != nil {
					t.Errorf("invalid singbox JSON: %v", err)
				}
			},
		},
		{
			name:       "explicit_clash",
			query:      "?format=clash",
			ua:         "curl/8.0",
			wantStatus: http.StatusOK,
			wantCT:     "application/yaml; charset=utf-8",
			checkBody: func(t *testing.T, body string) {
				if !strings.Contains(body, "proxy-groups:") {
					t.Errorf("expected Clash YAML body")
				}
			},
		},
		{
			name:       "explicit_html",
			query:      "?format=html",
			ua:         "sing-box/1.11.0",
			wantStatus: http.StatusOK,
			wantCT:     "text/html; charset=utf-8",
			checkBody: func(t *testing.T, body string) {
				if !strings.Contains(body, "<svg ") {
					t.Errorf("expected HTML with inline SVG QR")
				}
			},
		},
		{
			name:       "auto_singbox_ua_xhttp_fallback_vless",
			ua:         "sing-box/1.11.0",
			wantStatus: http.StatusOK,
			wantCT:     "text/plain; charset=utf-8",
			checkBody: func(t *testing.T, body string) {
				raw, err := base64.StdEncoding.DecodeString(body)
				if err != nil || !strings.HasPrefix(string(raw), "vless://") {
					t.Errorf("expected base64 vless fallback body for sing-box UA on XHTTP profile, got %q (err=%v)", body, err)
				}
			},
		},
		{
			name:       "auto_sfa_ua_xhttp_fallback_vless",
			ua:         "SFA/1.10.2 (Android)",
			wantStatus: http.StatusOK,
			wantCT:     "text/plain; charset=utf-8",
			checkBody: func(t *testing.T, body string) {
				raw, err := base64.StdEncoding.DecodeString(body)
				if err != nil || !strings.HasPrefix(string(raw), "vless://") {
					t.Errorf("expected base64 vless fallback body for SFA UA on XHTTP profile, got %q (err=%v)", body, err)
				}
			},
		},
		{
			name:       "auto_sfi_ua_xhttp_fallback_vless",
			ua:         "SFI/1.10.2 (iOS)",
			wantStatus: http.StatusOK,
			wantCT:     "text/plain; charset=utf-8",
			checkBody: func(t *testing.T, body string) {
				raw, err := base64.StdEncoding.DecodeString(body)
				if err != nil || !strings.HasPrefix(string(raw), "vless://") {
					t.Errorf("expected base64 vless fallback body for SFI UA on XHTTP profile, got %q (err=%v)", body, err)
				}
			},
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
			name:       "auto_vpn_client_with_html_accept_still_vless",
			ua:         "HiddifyNext/2.0.5",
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

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body=%q)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if tc.wantStatus == http.StatusBadRequest && prov.calls.Load() != beforeCalls {
				t.Errorf("invalid format %q must fail before calling provider", tc.query)
			}
			if gotCT := rec.Header().Get("Content-Type"); gotCT != tc.wantCT {
				t.Errorf("Content-Type = %q, want %q", gotCT, tc.wantCT)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
			}
			if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("X-Content-Type-Options = %q, want nosniff", rec.Header().Get("X-Content-Type-Options"))
			}
			if rec.Header().Get("Referrer-Policy") != "no-referrer" {
				t.Errorf("Referrer-Policy = %q, want no-referrer", rec.Header().Get("Referrer-Policy"))
			}

			if tc.wantStatus == http.StatusOK {
				wantUserinfo := SubscriptionUserinfo(p)
				if got := rec.Header().Get("Subscription-Userinfo"); got != wantUserinfo {
					t.Errorf("Subscription-Userinfo = %q, want %q", got, wantUserinfo)
				}
				wantTitle := "base64:" + base64.StdEncoding.EncodeToString([]byte("Waygate Personal"))
				if got := rec.Header().Get("Profile-Title"); got != wantTitle {
					t.Errorf("Profile-Title = %q, want %q", got, wantTitle)
				}
				if got := rec.Header().Get("Profile-Update-Interval"); got != "12" {
					t.Errorf("Profile-Update-Interval = %q, want 12", got)
				}
				if tc.wantCT == "text/html; charset=utf-8" {
					if rec.Header().Get("Content-Security-Policy") != HTMLContentSecurityPolicy() {
						t.Errorf("missing strict CSP on HTML response")
					}
					if rec.Header().Get("X-Frame-Options") != "DENY" {
						t.Errorf("missing X-Frame-Options: DENY on HTML response")
					}
				}
				if tc.wantCT == "application/json; charset=utf-8" {
					if got := rec.Header().Get(HeaderFormatWarning); got != WarningSingBoxXHTTPUnsupported {
						t.Errorf("%s = %q, want %q", HeaderFormatWarning, got, WarningSingBoxXHTTPUnsupported)
					}
				} else if got := rec.Header().Get(HeaderFormatWarning); got != "" {
					t.Errorf("unexpected %s=%q on non-singbox response", HeaderFormatWarning, got)
				}
			}

			if tc.checkBody != nil {
				tc.checkBody(t, rec.Body.String())
			}
		})
	}
}

func TestHandler_StatusEnforcementAllFormats(t *testing.T) {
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
		if err != nil {
			t.Fatalf("NewHandler failed: %v", err)
		}

		for _, format := range []string{"vless", "singbox", "clash"} {
			t.Run(st.name+"/"+format, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format="+format, nil)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)

				if rec.Code != http.StatusForbidden {
					t.Fatalf("status = %d, want 403 Forbidden", rec.Code)
				}
				if rec.Header().Get("Subscription-Userinfo") == "" {
					t.Errorf("expected Subscription-Userinfo header on 403 response")
				}
				body := rec.Body.String()
				for _, leak := range []string{p.SubToken, p.VLESSUUID, "198.51.100.10", "2001:db8::10", "relay.example.com", "vless://"} {
					if strings.Contains(body, leak) {
						t.Errorf("403 response leaked %q", leak)
					}
				}
			})
		}

		t.Run(st.name+"/html", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format=html", nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 OK for blocked HTML status notice", rec.Code)
			}
			body := rec.Body.String()
			for _, leak := range []string{"happ://", "v2rayng://", "hiddify://", "streisand://", "shadowrocket://", "198.51.100.10", "2001:db8::10", p.VLESSUUID, "<svg"} {
				if strings.Contains(body, leak) {
					t.Errorf("blocked HTML response leaked %q", leak)
				}
			}
		})
	}
}

func TestHandler_IsolationSecurityAndNoLeaks(t *testing.T) {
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
	if err != nil {
		t.Fatalf("NewHandler failed: %v", err)
	}

	// 1. /healthz returns 200 {"status":"ok"}.
	t.Run("healthz_get_and_head", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("healthz status = %d, want 200", rec.Code)
		}
		var out map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out["status"] != "ok" {
			t.Fatalf("healthz body = %q, want {\"status\":\"ok\"}", rec.Body.String())
		}

		headRec := httptest.NewRecorder()
		h.ServeHTTP(headRec, httptest.NewRequest(http.MethodHead, "/healthz", nil))
		if headRec.Code != http.StatusOK || headRec.Body.Len() != 0 {
			t.Fatalf("HEAD /healthz got status=%d bodyLen=%d", headRec.Code, headRec.Body.Len())
		}
	})

	// 2. Admin routes & unknown paths -> 404, zero provider calls.
	unknownPaths := []string{
		"/",
		"/api/v1/users",
		"/api/v1/nodes",
		"/api/v1/auth/login",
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
			if rec.Code != http.StatusNotFound {
				t.Errorf("GET %q = %d, want 404", path, rec.Code)
			}
			if prov.calls.Load() != before {
				t.Errorf("provider was called for forbidden/unknown path %q", path)
			}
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
			if rec.Code != http.StatusNotFound {
				t.Errorf("RawPath %q = %d, want 404", rawPath, rec.Code)
			}
			if prov.calls.Load() != before {
				t.Errorf("provider was called for encoded traversal %q", rawPath)
			}
		})
	}

	// 4. Non-GET/HEAD methods -> 405 Method Not Allowed with Allow header.
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		for _, target := range []string{"/healthz", "/sub-v1/" + p.SubToken} {
			t.Run(method+"_"+target, func(t *testing.T) {
				before := prov.calls.Load()
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
				if rec.Code != http.StatusMethodNotAllowed {
					t.Errorf("%s %s = %d, want 405", method, target, rec.Code)
				}
				if rec.Header().Get("Allow") != "GET, HEAD" {
					t.Errorf("Allow = %q, want GET, HEAD", rec.Header().Get("Allow"))
				}
				if prov.calls.Load() != before {
					t.Errorf("provider called on disallowed method %s", method)
				}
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
			if rec.Code != http.StatusNotFound {
				t.Errorf("bad token %q status = %d, want 404", tok, rec.Code)
			}
			if prov.calls.Load() != before {
				t.Errorf("provider called for invalid token format %q", tok)
			}
			if strings.Contains(rec.Body.String(), tok) {
				t.Errorf("404 response echoed malformed token %q", tok)
			}
		})
	}

	// 6. Unknown valid-format token -> 404 without echoing token.
	t.Run("unknown_token_no_echo", func(t *testing.T) {
		unknownTok := "unknown_valid_token_99999"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sub-v1/"+unknownTok, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
		if strings.Contains(rec.Body.String(), unknownTok) {
			t.Errorf("404 response echoed unknown token")
		}
	})

	// 7. Provider internal error -> 500 without leaking error details or token to response or logs.
	t.Run("provider_internal_error_no_leak", func(t *testing.T) {
		logBuf.Reset()
		secretErrText := "sqlite_internal_secret_dsn_detail"
		errProv := &stubProvider{err: errors.New(secretErrText)}
		eh, err := NewHandler("/sub-v1", errProv, WithLogger(logger))
		if err != nil {
			t.Fatalf("NewHandler failed: %v", err)
		}
		tok := "valid_token_internal_err_1"
		rec := httptest.NewRecorder()
		eh.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sub-v1/"+tok, nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
		if strings.Contains(rec.Body.String(), secretErrText) || strings.Contains(rec.Body.String(), tok) {
			t.Errorf("500 response leaked internal error or token: %q", rec.Body.String())
		}
		logged := logBuf.String()
		if strings.Contains(logged, secretErrText) || strings.Contains(logged, tok) {
			t.Errorf("logs leaked internal error or token: %q", logged)
		}
	})

	// 8. HEAD on valid subscription returns headers + Content-Length and empty body.
	t.Run("head_subscription", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/sub-v1/"+p.SubToken+"?format=vless", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("HEAD status = %d, want 200", rec.Code)
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("HEAD returned non-empty body len=%d", rec.Body.Len())
		}
		if rec.Header().Get("Content-Length") == "" || rec.Header().Get("Content-Length") == "0" {
			t.Errorf("expected non-zero Content-Length on HEAD, got %q", rec.Header().Get("Content-Length"))
		}
		if rec.Header().Get("Subscription-Userinfo") == "" {
			t.Errorf("missing Subscription-Userinfo on HEAD")
		}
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
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "https://sub.example.com/sub-v1/"+pNoURL.SubToken) {
			t.Errorf("expected trusted WithBaseURL in HTML output")
		}
		if strings.Contains(body, "evil-host.example.com") {
			t.Errorf("HTML output trusted spoofed Host header")
		}
		if pNoURL.SubscriptionURL != "" {
			t.Errorf("handler mutated provider-owned Profile.SubscriptionURL")
		}
	})
}

func TestHandler_ConcurrentAccessRaceFree(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.SubscriptionURL = ""
	prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}
	h, err := NewHandler("/s", prov,
		WithClock(func() time.Time { return now }),
		WithBaseURL("https://sub.example.com"),
	)
	if err != nil {
		t.Fatalf("NewHandler failed: %v", err)
	}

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
			if rec.Code != http.StatusOK {
				t.Errorf("concurrent request %d (%s) status = %d", idx, f, rec.Code)
			}
		}(i)
	}
	wg.Wait()
}

func TestHandler_SingBoxXHTTPWarningAndStrictMode(t *testing.T) {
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

	// Default (non-strict): explicit ?format=singbox serves sing-box 1.12 JSON with warning
	// header for XHTTP and without warning for non-XHTTP transports.
	hDefault, err := NewHandler("/s", prov, WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("NewHandler(default) failed: %v", err)
	}

	recXHTTP := httptest.NewRecorder()
	hDefault.ServeHTTP(recXHTTP, httptest.NewRequest(http.MethodGet, "/s/"+xhttpProf.SubToken+"?format=singbox", nil))
	if recXHTTP.Code != http.StatusOK {
		t.Fatalf("default singbox xhttp status = %d, want 200", recXHTTP.Code)
	}
	if got := recXHTTP.Header().Get(HeaderFormatWarning); got != WarningSingBoxXHTTPUnsupported {
		t.Errorf("default singbox xhttp warning = %q, want %q", got, WarningSingBoxXHTTPUnsupported)
	}
	assertSingBox112Schema(t, recXHTTP.Body.Bytes())

	recTCP := httptest.NewRecorder()
	hDefault.ServeHTTP(recTCP, httptest.NewRequest(http.MethodGet, "/s/"+tcpProf.SubToken+"?format=singbox", nil))
	if recTCP.Code != http.StatusOK {
		t.Fatalf("default singbox tcp status = %d, want 200", recTCP.Code)
	}
	if got := recTCP.Header().Get(HeaderFormatWarning); got != "" {
		t.Errorf("tcp singbox must not emit warning header, got %q", got)
	}
	assertSingBox112Schema(t, recTCP.Body.Bytes())

	// Strict mode: fails closed with 422 for explicit ?format=singbox on XHTTP profiles,
	// while auto-detected sing-box/SFA/SFI UAs without ?format= fall back to VLESS on XHTTP
	// profiles and receive sing-box 1.12 JSON on non-XHTTP (tcp/ws/grpc) profiles.
	hStrict, err := NewHandler("/s", prov,
		WithClock(func() time.Time { return now }),
		WithStrictSingBoxTransport(true),
	)
	if err != nil {
		t.Fatalf("NewHandler(strict) failed: %v", err)
	}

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
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422", rec.Code)
			}
			if got := rec.Header().Get(HeaderFormatWarning); got != WarningSingBoxXHTTPUnsupported {
				t.Errorf("%s = %q, want %q", HeaderFormatWarning, got, WarningSingBoxXHTTPUnsupported)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("missing Cache-Control: no-store on 422")
			}
			body := rec.Body.String()
			for _, secret := range []string{xhttpProf.SubToken, xhttpProf.VLESSUUID, "198.51.100.10", "2001:db8::10"} {
				if strings.Contains(body, secret) {
					t.Errorf("422 response leaked %q", secret)
				}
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
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d, want 200 (body=%q)", rec.Code, rec.Body.String())
				}
				if gotCT := rec.Header().Get("Content-Type"); gotCT != "text/plain; charset=utf-8" {
					t.Errorf("Content-Type = %q, want text/plain; charset=utf-8", gotCT)
				}
				if gotWarn := rec.Header().Get(HeaderFormatWarning); gotWarn != "" {
					t.Errorf("unexpected %s=%q on VLESS fallback", HeaderFormatWarning, gotWarn)
				}
				raw, err := base64.StdEncoding.DecodeString(rec.Body.String())
				if err != nil || !strings.HasPrefix(string(raw), "vless://") {
					t.Errorf("expected base64 VLESS fallback body, got %q (err=%v)", rec.Body.String(), err)
				}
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
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d, want 200 (body=%q)", rec.Code, rec.Body.String())
				}
				if gotCT := rec.Header().Get("Content-Type"); gotCT != "application/json; charset=utf-8" {
					t.Errorf("Content-Type = %q, want application/json; charset=utf-8", gotCT)
				}
				if gotWarn := rec.Header().Get(HeaderFormatWarning); gotWarn != "" {
					t.Errorf("non-XHTTP (%s) singbox must not emit warning header, got %q", profTC.name, gotWarn)
				}
				assertSingBox112Schema(t, rec.Body.Bytes())
			})
		}
	}

	// Strict mode still allows TCP/Vision sing-box (without warning) and VLESS/Clash/HTML for XHTTP profiles.
	for _, tok := range []string{tcpProf.SubToken, visionProf.SubToken} {
		recStrict := httptest.NewRecorder()
		hStrict.ServeHTTP(recStrict, httptest.NewRequest(http.MethodGet, "/s/"+tok+"?format=singbox", nil))
		if recStrict.Code != http.StatusOK || recStrict.Header().Get(HeaderFormatWarning) != "" {
			t.Fatalf("strict singbox (%s) got status=%d warning=%q, want 200 and no warning", tok, recStrict.Code, recStrict.Header().Get(HeaderFormatWarning))
		}
		doc := assertSingBox112Schema(t, recStrict.Body.Bytes())
		for _, item := range doc["outbounds"].([]any) {
			ob := item.(map[string]any)
			if ob["type"] == "vless" {
				if ob["flow"] != "xtls-rprx-vision" {
					t.Errorf("singbox (%s) vless flow = %v, want xtls-rprx-vision", tok, ob["flow"])
				}
				if _, hasTr := ob["transport"]; hasTr {
					t.Errorf("singbox (%s) vless must omit transport, got %v", tok, ob["transport"])
				}
			}
		}
	}

	for _, fmtName := range []string{"vless", "clash", "html"} {
		rec := httptest.NewRecorder()
		hStrict.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/s/"+xhttpProf.SubToken+"?format="+fmtName, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("strict mode format=%s status = %d, want 200", fmtName, rec.Code)
		}
	}

	// Inactive profile still returns 403 before strict transport checks (no info leak).
	recInactive := httptest.NewRecorder()
	hStrict.ServeHTTP(recInactive, httptest.NewRequest(http.MethodGet, "/s/"+disabledProf.SubToken+"?format=singbox", nil))
	if recInactive.Code != http.StatusForbidden {
		t.Fatalf("inactive profile in strict mode status = %d, want 403", recInactive.Code)
	}
	if got := recInactive.Header().Get(HeaderFormatWarning); got != "" {
		t.Errorf("inactive 403 must not emit %s, got %q", HeaderFormatWarning, got)
	}
}

func TestResolveFormatForProfile(t *testing.T) {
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

	for _, ua := range []string{"sing-box/1.12.0", "SFA/1.12.0 (Android)", "SFI/1.12.0 (iOS)"} {
		req := httptest.NewRequest(http.MethodGet, "/s/tok", nil)
		req.Header.Set("User-Agent", ua)

		if got, err := ResolveFormatForProfile(req, xhttpProf); err != nil || got != FormatVLESS {
			t.Errorf("ResolveFormatForProfile(ua=%q, xhttp) = (%q, %v), want (vless, nil)", ua, got, err)
		}
		if got, err := ResolveFormatForProfile(req, tcpProf); err != nil || got != FormatSingBox {
			t.Errorf("ResolveFormatForProfile(ua=%q, tcp) = (%q, %v), want (singbox, nil)", ua, got, err)
		}
		if got, err := ResolveFormatForProfile(req, visionProf); err != nil || got != FormatSingBox {
			t.Errorf("ResolveFormatForProfile(ua=%q, vision) = (%q, %v), want (singbox, nil)", ua, got, err)
		}
	}

	// Explicit ?format=singbox overrides profile fallback.
	reqExplicit := httptest.NewRequest(http.MethodGet, "/s/tok?format=singbox", nil)
	reqExplicit.Header.Set("User-Agent", "sing-box/1.12.0")
	if got, err := ResolveFormatForProfile(reqExplicit, xhttpProf); err != nil || got != FormatSingBox {
		t.Errorf("ResolveFormatForProfile(explicit singbox, xhttp) = (%q, %v), want (singbox, nil)", got, err)
	}

	// Invalid format still fails closed.
	reqBad := httptest.NewRequest(http.MethodGet, "/s/tok?format=invalid", nil)
	if _, err := ResolveFormatForProfile(reqBad, xhttpProf); !errors.Is(err, ErrInvalidFormat) {
		t.Errorf("expected ErrInvalidFormat, got %v", err)
	}
}
