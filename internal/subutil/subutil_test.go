package subutil

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHasUnsafePath(t *testing.T) {
	t.Parallel()

	assert.True(t, HasUnsafePath(nil))
	assert.True(t, HasUnsafePath(&url.URL{Path: ""}))
	assert.True(t, HasUnsafePath(&url.URL{Path: "sub/token"}))
	assert.True(t, HasUnsafePath(&url.URL{Path: "/sub/../admin"}))
	assert.True(t, HasUnsafePath(&url.URL{Path: "/sub//token"}))
	assert.True(t, HasUnsafePath(&url.URL{Path: "/sub\\token"}))
	assert.True(t, HasUnsafePath(&url.URL{Path: "/sub/\x00token"}))
	assert.True(t, HasUnsafePath(&url.URL{Path: "/sub/token", RawPath: "/sub/%2ftoken"}))
	assert.True(t, HasUnsafePath(&url.URL{Path: "/sub/token", RawPath: "/sub/%5Ctoken"}))
	assert.True(t, HasUnsafePath(&url.URL{Path: "/sub/token", RawPath: "/sub/%2e%2e/token"}))
	assert.True(t, HasUnsafePath(&url.URL{Path: "/sub/token", RawPath: "/sub/%00token"}))
	assert.True(t, HasUnsafePath(&url.URL{Path: "/sub/token", RawPath: "/sub//token"}))

	assert.False(t, HasUnsafePath(&url.URL{Path: "/sub/token1234567890"}))
	assert.False(t, HasUnsafePath(&url.URL{Path: "/healthz"}))
}

func TestParseFormat(t *testing.T) {
	t.Parallel()

	cases := []struct {
		raw  string
		want Format
	}{
		{"vless", FormatVLESS},
		{"  SINGBOX ", FormatSingBox},
		{"clash", FormatClash},
		{"html", FormatHTML},
		{"json", FormatJSON},
		{"xray", FormatXray},
		{"xray-json", FormatXray},
	}
	for _, tc := range cases {
		got, err := ParseFormat(tc.raw)
		require.NoErrorf(t, err, "ParseFormat(%q)", tc.raw)
		assert.Equal(t, tc.want, got)
	}

	for _, bad := range []string{"", "yaml", "unknown", "vless,clash"} {
		_, err := ParseFormat(bad)
		require.ErrorIsf(t, err, ErrInvalidFormat, "ParseFormat(%q)", bad)
	}
}

func TestResolveFormatWithExplicit(t *testing.T) {
	t.Parallel()

	t.Run("nil_request_defaults_to_vless", func(t *testing.T) {
		got, explicit, err := ResolveFormatWithExplicit(nil)
		require.NoError(t, err)
		assert.Equal(t, FormatVLESS, got)
		assert.False(t, explicit)
	})

	t.Run("explicit_query_wins_over_headers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/sub/tok?format=singbox", nil)
		req.Header.Set("User-Agent", "Mozilla/5.0")
		req.Header.Set("Accept", "text/html")

		got, explicit, err := ResolveFormatWithExplicit(req)
		require.NoError(t, err)
		assert.Equal(t, FormatSingBox, got)
		assert.True(t, explicit)
	})

	t.Run("repeated_or_malformed_query_fails_closed", func(t *testing.T) {
		for _, target := range []string{
			"/sub/tok?format=vless&format=clash",
			"/sub/tok?format=invalid",
			"/sub/tok?a=%ZZ",
		} {
			req := httptest.NewRequest(http.MethodGet, target, nil)
			_, _, err := ResolveFormatWithExplicit(req)
			require.ErrorIsf(t, err, ErrInvalidFormat, "target=%q", target)
		}
	})

	t.Run("ua_and_accept_autodetection", func(t *testing.T) {
		cases := []struct {
			name   string
			ua     string
			accept string
			want   Format
		}{
			{"sing_box", "sing-box 1.11", "*/*", FormatSingBox},
			{"sfa_token", "SFA/1.11", "*/*", FormatSingBox},
			{"sfm_token", "SFM/1.12.0 (macOS)", "*/*", FormatSingBox},
			{"sft_token", "SFT/1.11.2 (tvOS)", "*/*", FormatSingBox},
			{"sfa_word_not_matched", "TransferAgent/1.0", "text/html", FormatHTML},
			{"sfm_word_not_matched", "SoftModem/1.0", "text/html", FormatHTML},
			{"sft_word_not_matched", "SwiftTransfer/1.0", "text/html", FormatHTML},
			{"clash_mihomo", "Mihomo/1.19", "*/*", FormatClash},
			{"meta_token", "Clash.Meta/1.18", "*/*", FormatClash},
			{"hiddify_routed_to_clash", "HiddifyNext/2.0.5", "text/html,*/*", FormatClash},
			{"hiddify_full_ua_wins_over_singbox", "HiddifyNext/2.1.1 (windows) like ClashMeta v2ray sing-box", "*/*", FormatClash},
			{"hiddify_full_ua_with_html_accept", "HiddifyNext/2.1.1 (windows) like ClashMeta v2ray sing-box", "text/html,*/*", FormatClash},
			{"browser_html", "Mozilla/5.0", "text/html,application/xhtml+xml", FormatHTML},
			{"browser_html_q0", "Mozilla/5.0", "text/html;q=0, application/json", FormatJSON},
			{"vpn_client_ignores_html_accept", "Happ/2.0", "text/html,*/*", FormatVLESS},
			{"api_json", "curl/8.7", "application/json", FormatJSON},
			{"fallback_vless", "curl/8.7", "*/*", FormatVLESS},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, "/sub/tok", nil)
				req.Header.Set("User-Agent", tc.ua)
				req.Header.Set("Accept", tc.accept)
				got, explicit, err := ResolveFormatWithExplicit(req)
				require.NoError(t, err)
				assert.Equal(t, tc.want, got)
				assert.False(t, explicit)
			})
		}
	})
}

func TestSingBoxCompatDetectionAndResolution(t *testing.T) {
	t.Parallel()

	detectCases := []struct {
		ua   string
		want string
	}{
		{"", SingBoxCompatModern},
		{"curl/8.7.1", SingBoxCompatModern},
		{"sing-box/1.9.7", SingBoxCompatLegacy110},
		{"sing-box/1.10.3", SingBoxCompatLegacy110},
		{"sing-box v1.10.0", SingBoxCompatLegacy110},
		{"sing-box 1.11.4", SingBoxCompatLegacy},
		{"sing-box/v1.11.0", SingBoxCompatLegacy},
		{"sing-box/1.12.0", SingBoxCompatModern},
		{"sing-box/1.12.0-beta.1", SingBoxCompatModern},
		{"sing-box/1.13.0", SingBoxCompatModern},
		{"SFA/1.10.2 (Android)", SingBoxCompatLegacy110},
		{"SFA/1.11.0 (Android)", SingBoxCompatLegacy},
		{"SFA/v1.11.2 (Android)", SingBoxCompatLegacy},
		{"SFA/1.12", SingBoxCompatModern},
		{"SFA/1.12.0 (Android)", SingBoxCompatModern},
		{"SFI/1.11.2 (iOS)", SingBoxCompatLegacy},
		{"SFI/1.12.1 (iOS)", SingBoxCompatModern},
		{"SFM/1.11.0 (macOS)", SingBoxCompatLegacy},
		{"SFM/1.12.0 (macOS)", SingBoxCompatModern},
		{"SFT/1.10.5 (tvOS)", SingBoxCompatLegacy110},
		{"SFT/1.12.0 (tvOS)", SingBoxCompatModern},
		{"SoftModem/1.10.0", SingBoxCompatModern},
	}
	for _, tc := range detectCases {
		assert.Equalf(t, tc.want, DetectSingBoxCompat(tc.ua), "DetectSingBoxCompat(%q)", tc.ua)
	}

	// Explicit query param overrides UA detection; "auto" defers to UA.
	reqLegacy110 := httptest.NewRequest(http.MethodGet, "/sub/tok?singbox_compat=1.10", nil)
	reqLegacy110.Header.Set("User-Agent", "sing-box/1.12.0")
	got, err := ResolveSingBoxCompat(reqLegacy110)
	require.NoError(t, err)
	assert.Equal(t, SingBoxCompatLegacy110, got)

	reqLegacy := httptest.NewRequest(http.MethodGet, "/sub/tok?singbox_compat=1.11", nil)
	reqLegacy.Header.Set("User-Agent", "sing-box/1.12.0")
	got, err = ResolveSingBoxCompat(reqLegacy)
	require.NoError(t, err)
	assert.Equal(t, SingBoxCompatLegacy, got)

	reqModern := httptest.NewRequest(http.MethodGet, "/sub/tok?singbox_compat=1.12", nil)
	reqModern.Header.Set("User-Agent", "SFA/1.10.2")
	got, err = ResolveSingBoxCompat(reqModern)
	require.NoError(t, err)
	assert.Equal(t, SingBoxCompatModern, got)

	reqAuto := httptest.NewRequest(http.MethodGet, "/sub/tok?singbox_compat=auto", nil)
	reqAuto.Header.Set("User-Agent", "SFI/1.11.0")
	got, err = ResolveSingBoxCompat(reqAuto)
	require.NoError(t, err)
	assert.Equal(t, SingBoxCompatLegacy, got)

	for _, bad := range []string{
		"/sub/tok?singbox_compat=1.9",
		"/sub/tok?singbox_compat=invalid",
		"/sub/tok?singbox_compat=1.11&singbox_compat=1.12",
		"/sub/tok?a=%ZZ",
	} {
		req := httptest.NewRequest(http.MethodGet, bad, nil)
		_, err := ResolveSingBoxCompat(req)
		require.ErrorIsf(t, err, ErrInvalidSingBoxCompat, "target=%q", bad)
	}
}

func TestNegotiatePageLang(t *testing.T) {
	t.Parallel()

	cases := []struct {
		header string
		want   string
	}{
		{"", ""},
		{"de-DE, fr;q=0.8", ""},
		{"ru-RU,ru;q=0.9,en-US;q=0.8", LangRU},
		{"en-US,en;q=0.9,ru;q=0.8", LangEN},
		{"de-DE, en-GB;q=0.5, ru;q=0.9", LangRU},
		{"ru;q=0, en;q=0.5", LangEN},
		{"ru;q=invalid, en;q=0.5", LangEN},
		{"EN-us;Q=0.7", LangEN},
	}
	for _, tc := range cases {
		assert.Equalf(t, tc.want, NegotiatePageLang(tc.header), "NegotiatePageLang(%q)", tc.header)
	}
}
