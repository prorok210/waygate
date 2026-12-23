package mirror

import (
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/prorok210/waygate/internal/proto"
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

func TestMirrorCacheBypassesHWIDRequestsAndResponses(t *testing.T) {
	t.Parallel()

	cm := &compiledMirror{
		item: proto.MirrorSyncItem{
			ID:        42,
			Domain:    "hwid.example.com",
			SubPrefix: "s",
		},
	}

	plainReq := httptest.NewRequest(http.MethodGet, "/s/valid-token-123456?format=vless", nil)
	plainLookup := buildMirrorCacheLookup(plainReq, cm)
	assert.True(t, plainLookup.hasToken)
	assert.True(t, plainLookup.canCache)

	hwidReq := httptest.NewRequest(http.MethodGet, "/s/valid-token-123456?format=vless", nil)
	hwidReq.Header.Set(headerHWID, "device-abc")
	hwidLookup := buildMirrorCacheLookup(hwidReq, cm)
	assert.True(t, hwidLookup.hasToken, "token hash must still be tracked for invalidation on 401/403/404/410")
	assert.Equal(t, plainLookup.tokenHash, hwidLookup.tokenHash)
	assert.False(t, hwidLookup.canCache, "X-HWID requests must bypass shared stale cache")

	assert.False(t, isHWIDBoundResponse(http.Header{}))
	assert.False(t, isHWIDBoundResponse(http.Header{"Vary": {"Accept-Encoding"}}))
	assert.True(t, isHWIDBoundResponse(http.Header{"Vary": {"Accept-Encoding, x-hwid"}}))
	assert.True(t, isHWIDBoundResponse(http.Header{"Vary": {"Accept-Language", "X-HWID"}}))
	assert.True(t, isHWIDBoundResponse(http.Header{headerDeviceWarning: {"device-limit-exceeded"}}))
}

func TestMirrorStaleCacheLeaseChecksFailClosed(t *testing.T) {
	t.Parallel()

	cache := newMirrorStaleCache(nil)
	tokA := sha256.Sum256([]byte("token-a"))
	tokB := sha256.Sum256([]byte("token-b"))
	keyA := mirrorCacheKey{mirrorID: 1, tokenHash: tokA, format: "vless"}
	now := time.Date(2026, 12, 14, 16, 0, 0, 0, time.UTC)

	// Nil lease, wrong-token lease, and released lease must all fail closed.
	assert.False(t, cache.PutIfValid(keyA, http.Header{}, []byte("body"), now, nil))
	leaseB := cache.BeginInFlight(tokB)
	defer leaseB.Release()
	assert.False(t, cache.PutIfValid(keyA, http.Header{}, []byte("body"), now, leaseB))

	leaseA := cache.BeginInFlight(tokA)
	assert.True(t, cache.PutIfValid(keyA, http.Header{}, []byte("body"), now, leaseA))
	leaseA.Release()

	_, _, okNil := cache.GetIfValid(keyA, now, nil)
	assert.False(t, okNil)
	_, _, okReleased := cache.GetIfValid(keyA, now, leaseA)
	assert.False(t, okReleased)
	_, _, okWrongTok := cache.GetIfValid(keyA, now, leaseB)
	assert.False(t, okWrongTok)

	leaseA2 := cache.BeginInFlight(tokA)
	defer leaseA2.Release()
	_, body, okValid := cache.GetIfValid(keyA, now, leaseA2)
	assert.True(t, okValid)
	assert.Equal(t, "body", string(body))
}
