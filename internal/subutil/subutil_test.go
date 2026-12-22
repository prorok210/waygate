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
			{"sfa_word_not_matched", "TransferAgent/1.0", "text/html", FormatHTML},
			{"clash_mihomo", "Mihomo/1.19", "*/*", FormatClash},
			{"meta_token", "Clash.Meta/1.18", "*/*", FormatClash},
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
