package agent

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeMirrorCacheFormat(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		target string
		ua     string
		lang   string
		want   string
		wantOK bool
	}{
		{
			name:   "auto_singbox_110",
			target: "/s/tok",
			ua:     "SFA/1.10.2 (Android)",
			want:   "singbox:auto:1.10",
			wantOK: true,
		},
		{
			name:   "auto_singbox_111",
			target: "/s/tok",
			ua:     "sing-box/v1.11.0",
			want:   "singbox:auto:1.11",
			wantOK: true,
		},
		{
			name:   "auto_singbox_112",
			target: "/s/tok",
			ua:     "SFM/1.12.0 (macOS)",
			want:   "singbox:auto:1.12",
			wantOK: true,
		},
		{
			name:   "explicit_singbox_ua_110",
			target: "/s/tok?format=singbox",
			ua:     "SFA/1.10.2 (Android)",
			want:   "singbox:1.10",
			wantOK: true,
		},
		{
			name:   "explicit_singbox_ua_111",
			target: "/s/tok?format=singbox",
			ua:     "SFI/1.11.2 (iOS)",
			want:   "singbox:1.11",
			wantOK: true,
		},
		{
			name:   "explicit_singbox_ua_112",
			target: "/s/tok?format=singbox",
			ua:     "curl/8.7",
			want:   "singbox:1.12",
			wantOK: true,
		},
		{
			name:   "explicit_singbox_compat_override_110",
			target: "/s/tok?format=singbox&singbox_compat=1.10",
			ua:     "sing-box/1.12.0",
			want:   "singbox:1.10",
			wantOK: true,
		},
		{
			name:   "explicit_singbox_compat_override_111",
			target: "/s/tok?format=singbox&singbox_compat=1.11",
			ua:     "sing-box/1.12.0",
			want:   "singbox:1.11",
			wantOK: true,
		},
		{
			name:   "explicit_singbox_compat_auto_uses_ua",
			target: "/s/tok?format=singbox&singbox_compat=auto",
			ua:     "SFA/v1.11.2",
			want:   "singbox:1.11",
			wantOK: true,
		},
		{
			name:   "invalid_singbox_compat_rejected",
			target: "/s/tok?format=singbox&singbox_compat=1.9",
			ua:     "sing-box/1.12.0",
			want:   "",
			wantOK: false,
		},
		{
			name:   "duplicate_singbox_compat_rejected",
			target: "/s/tok?format=singbox&singbox_compat=1.11&singbox_compat=1.12",
			ua:     "sing-box/1.12.0",
			want:   "",
			wantOK: false,
		},
		{
			name:   "hiddify_full_ua_cached_as_clash",
			target: "/s/tok",
			ua:     "HiddifyNext/2.1.1 (windows) like ClashMeta v2ray sing-box",
			want:   "clash",
			wantOK: true,
		},
		{
			name:   "html_with_lang",
			target: "/s/tok?format=html",
			ua:     "Mozilla/5.0",
			lang:   "ru-RU,ru;q=0.9",
			want:   "html:ru",
			wantOK: true,
		},
		{
			name:   "vless_default",
			target: "/s/tok",
			ua:     "curl/8.7",
			want:   "vless",
			wantOK: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			if tc.ua != "" {
				req.Header.Set("User-Agent", tc.ua)
			}
			if tc.lang != "" {
				req.Header.Set("Accept-Language", tc.lang)
			}
			got, ok := normalizeMirrorCacheFormat(req)
			assert.Equal(t, tc.wantOK, ok)
			assert.Equal(t, tc.want, got)
		})
	}
}
