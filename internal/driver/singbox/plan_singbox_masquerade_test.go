package singbox_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/topology"
)

func TestParseSingboxMasqueradeValidFormats(t *testing.T) {
	tests := []struct {
		name       string
		masquerade string
		wantJSON   string
		wantNil    bool
	}{
		{
			name:       "empty string normalizes to nil",
			masquerade: `""`,
			wantNil:    true,
		},
		{
			name:       "whitespace string normalizes to nil",
			masquerade: `"   "`,
			wantNil:    true,
		},
		{
			name:       "null normalizes to nil",
			masquerade: `null`,
			wantNil:    true,
		},
		{
			name:       "https proxy URL string backward compat",
			masquerade: `"https://example.com"`,
			wantJSON:   `"https://example.com"`,
		},
		{
			name:       "http proxy URL string trimmed",
			masquerade: `"  http://127.0.0.1:8080/  "`,
			wantJSON:   `"http://127.0.0.1:8080/"`,
		},
		{
			name:       "file URL string absolute path",
			masquerade: `"file:///var/lib/cover-site"`,
			wantJSON:   `"file:///var/lib/cover-site"`,
		},
		{
			name:       "file URL string with trailing slash",
			masquerade: `"file:///var/lib/cover-site/public/"`,
			wantJSON:   `"file:///var/lib/cover-site/public/"`,
		},
		{
			name:       "structured file object",
			masquerade: `{"type":"file","directory":"/var/lib/cover-site"}`,
			wantJSON:   `{"type":"file","directory":"/var/lib/cover-site"}`,
		},
		{
			name:       "structured file object trims directory",
			masquerade: `{"type":"FILE","directory":"  /var/lib/cover-site  "}`,
			wantJSON:   `{"type":"file","directory":"/var/lib/cover-site"}`,
		},
		{
			name:       "structured proxy object with rewrite_host",
			masquerade: `{"type":"proxy","url":"https://example.com","rewrite_host":true}`,
			wantJSON:   `{"type":"proxy","url":"https://example.com","rewrite_host":true}`,
		},
		{
			name:       "structured proxy object without rewrite_host",
			masquerade: `{"type":"proxy","url":"https://example.com"}`,
			wantJSON:   `{"type":"proxy","url":"https://example.com"}`,
		},
		{
			name:       "structured string object with headers and multiline content",
			masquerade: "{\"type\":\"string\",\"status_code\":200,\"headers\":{\"Content-Type\":\"text/html\"},\"content\":\"<!doctype html>\\n<h1>ok</h1>\"}",
			wantJSON:   "{\"type\":\"string\",\"status_code\":200,\"headers\":{\"Content-Type\":\"text/html\"},\"content\":\"\\u003c!doctype html\\u003e\\n\\u003ch1\\u003eok\\u003c/h1\\u003e\"}",
		},
		{
			name:       "structured string object status only",
			masquerade: `{"type":"string","status_code":404}`,
			wantJSON:   `{"type":"string","status_code":404}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw := `{"client_inbounds":[{"tag":"hy2-443","protocol":"hysteria2","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","masquerade":` + tc.masquerade + `}]}`
			cfg, err := driversingbox.ParseSingboxCoreConfig(raw)
			require.NoError(t, err)
			require.Len(t, cfg.ClientInbounds, 1)
			if tc.wantNil {
				assert.Nil(t, cfg.ClientInbounds[0].Masquerade)
				return
			}
			require.NotNil(t, cfg.ClientInbounds[0].Masquerade)
			got, err := json.Marshal(cfg.ClientInbounds[0].Masquerade)
			require.NoError(t, err)
			assert.Equal(t, tc.wantJSON, string(got))
		})
	}
}

func TestParseSingboxMasqueradeRejectsInvalidInputs(t *testing.T) {
	tooLongDir := "file:///var/" + strings.Repeat("a", 4096)
	tooLongContent := strings.Repeat("x", driversingbox.MaxSingboxMasqueradeContentBytes+1)

	tests := []struct {
		name       string
		protocol   string
		masquerade string
	}{
		{name: "file empty path", protocol: "hysteria2", masquerade: `"file://"`},
		{name: "file two slashes relative path", protocol: "hysteria2", masquerade: `"file://var/lib/cover-site"`},
		{name: "file one slash path", protocol: "hysteria2", masquerade: `"file:/var/lib/cover-site"`},
		{name: "file opaque relative", protocol: "hysteria2", masquerade: `"file:cover-site"`},
		{name: "file uppercase scheme", protocol: "hysteria2", masquerade: `"FILE:///var/lib/cover-site"`},
		{name: "file with host authority", protocol: "hysteria2", masquerade: `"file://example.com/var/lib/cover-site"`},
		{name: "file with query", protocol: "hysteria2", masquerade: `"file:///var/lib/cover-site?x=1"`},
		{name: "file with trailing empty query", protocol: "hysteria2", masquerade: `"file:///var/lib/cover-site?"`},
		{name: "file with fragment", protocol: "hysteria2", masquerade: `"file:///var/lib/cover-site#top"`},
		{name: "file with trailing empty fragment", protocol: "hysteria2", masquerade: `"file:///var/lib/cover-site#"`},
		{name: "file path traversal dotdot", protocol: "hysteria2", masquerade: `"file:///var/lib/../etc"`},
		{name: "file encoded traversal", protocol: "hysteria2", masquerade: `"file:///var/lib/%2e%2e/etc"`},
		{name: "file encoded slash traversal", protocol: "hysteria2", masquerade: `"file:///var/lib/..%2fetc"`},
		{name: "file encoded null byte", protocol: "hysteria2", masquerade: `"file:///var/lib/cover%00site"`},
		{name: "file literal control char", protocol: "hysteria2", masquerade: "\"file:///var/lib/cover\\nsite\""},
		{name: "file forbidden semicolon", protocol: "hysteria2", masquerade: `"file:///var/lib/cover;site"`},
		{name: "file too long", protocol: "hysteria2", masquerade: `"` + tooLongDir + `"`},
		{name: "unsupported scheme", protocol: "hysteria2", masquerade: `"ftp://example.com"`},
		{name: "missing host in https URL", protocol: "hysteria2", masquerade: `"https://"`},
		{name: "non-string non-object value", protocol: "hysteria2", masquerade: `123`},
		{name: "empty object", protocol: "hysteria2", masquerade: `{}`},
		{name: "unknown type", protocol: "hysteria2", masquerade: `{"type":"redirect","url":"https://example.com"}`},
		{name: "unknown field in object", protocol: "hysteria2", masquerade: `{"type":"file","directory":"/var/lib/cover-site","extra":true}`},
		{name: "object file missing directory", protocol: "hysteria2", masquerade: `{"type":"file"}`},
		{name: "object file relative directory", protocol: "hysteria2", masquerade: `{"type":"file","directory":"var/lib/cover-site"}`},
		{name: "object file traversal directory", protocol: "hysteria2", masquerade: `{"type":"file","directory":"/var/lib/../etc"}`},
		{name: "object file with control char", protocol: "hysteria2", masquerade: "{\"type\":\"file\",\"directory\":\"/var/lib/a\\u0007b\"}"},
		{name: "object file with proxy field", protocol: "hysteria2", masquerade: `{"type":"file","directory":"/var/lib/cover-site","url":"https://example.com"}`},
		{name: "object file with rewrite_host", protocol: "hysteria2", masquerade: `{"type":"file","directory":"/var/lib/cover-site","rewrite_host":true}`},
		{name: "object proxy missing url", protocol: "hysteria2", masquerade: `{"type":"proxy"}`},
		{name: "object proxy file url rejected", protocol: "hysteria2", masquerade: `{"type":"proxy","url":"file:///var/lib/cover-site"}`},
		{name: "object proxy with directory", protocol: "hysteria2", masquerade: `{"type":"proxy","url":"https://example.com","directory":"/var/lib/cover-site"}`},
		{name: "object string invalid status code low", protocol: "hysteria2", masquerade: `{"type":"string","status_code":99}`},
		{name: "object string invalid status code high", protocol: "hysteria2", masquerade: `{"type":"string","status_code":600}`},
		{name: "object string invalid header name", protocol: "hysteria2", masquerade: `{"type":"string","headers":{"Bad Header":"ok"}}`},
		{name: "object string header value with control char", protocol: "hysteria2", masquerade: "{\"type\":\"string\",\"headers\":{\"X-Test\":\"a\\nb\"}}"},
		{name: "object string content control char", protocol: "hysteria2", masquerade: "{\"type\":\"string\",\"content\":\"bad\\u0000body\"}"},
		{name: "object string content too large", protocol: "hysteria2", masquerade: `{"type":"string","content":"` + tooLongContent + `"}`},
		{name: "object string with rewrite_host", protocol: "hysteria2", masquerade: `{"type":"string","rewrite_host":true}`},
		{name: "masquerade object on non-hysteria2 inbound", protocol: "tuic", masquerade: `{"type":"file","directory":"/var/lib/cover-site"}`},
		{name: "masquerade empty object on non-hysteria2 inbound", protocol: "tuic", masquerade: `{}`},
		{name: "masquerade string on non-hysteria2 inbound", protocol: "tuic", masquerade: `"file:///var/lib/cover-site"`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw := `{"client_inbounds":[{"tag":"inb-443","protocol":"` + tc.protocol + `","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","masquerade":` + tc.masquerade + `}]}`
			_, err := driversingbox.ParseSingboxCoreConfig(raw)
			require.Error(t, err)
		})
	}
}

func TestSingboxMasqueradeCloneAndMixedValidation(t *testing.T) {
	orig := &driversingbox.Masquerade{
		Type:       driversingbox.SingboxMasqueradeTypeString,
		StatusCode: 200,
		Headers:    map[string]string{"Content-Type": "text/plain"},
		Content:    "ok",
	}
	cloned := orig.Clone()
	cloned.Headers["Content-Type"] = "text/html"
	assert.Equal(t, "text/plain", orig.Headers["Content-Type"])

	inb := &driversingbox.InboundConfig{
		Tag:        "hy2-443",
		Protocol:   topology.ClientProtocolHysteria2,
		Masquerade: &driversingbox.Masquerade{Raw: "https://example.com", Type: driversingbox.SingboxMasqueradeTypeFile},
	}
	err := driversingbox.ValidateSingboxMasqueradeForTest(inb)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot mix")
}
