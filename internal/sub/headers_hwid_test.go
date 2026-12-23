package sub

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeDeviceTracker struct {
	lastHash   string
	lastPrefix string
	lastUA     string
	result     DeviceCheckResult
	err        error
	calls      int
}

func (f *fakeDeviceTracker) CheckAndRecordDevice(_ context.Context, _, hwidHash, hwidPrefix, ua string, _ time.Time) (DeviceCheckResult, error) {
	f.calls++
	f.lastHash = hwidHash
	f.lastPrefix = hwidPrefix
	f.lastUA = ua
	return f.result, f.err
}

func TestExtendedSubscriptionHeadersAndSafety(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	t.Run("emits extended headers with base64 announcement and anti-leak flags", func(t *testing.T) {
		p := sampleActiveProfile(now)
		p.ProfileTitle = "Мой Профиль\r\nInjected: bad"
		p.SubscriptionURL = ""
		p.PageConfig = &PageConfig{
			SupportURL:   "https://support.example.com/help",
			Announcement: "Плановое обновление\r\nX-Evil: 1",
			AnnounceURL:  "https://status.example.com/notice",
		}
		prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}
		h, err := NewHandler("s", prov, WithClock(func() time.Time { return now }), WithBaseURL("https://sub.example.com"))
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format=vless", nil)
		req.Host = "evil.example.net"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "https://sub.example.com/s/"+p.SubToken, rec.Header().Get("profile-web-page-url"))
		assert.NotContains(t, rec.Header().Get("profile-web-page-url"), "evil.example.net")
		assert.Equal(t, "https://support.example.com/help", rec.Header().Get("support-url"))
		assert.Equal(t, "https://status.example.com/notice", rec.Header().Get("announce-url"))
		assert.Equal(t, "base64:"+base64.StdEncoding.EncodeToString([]byte("Плановое обновлениеX-Evil: 1")), rec.Header().Get("announce"))
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		assert.Equal(t, "noindex, nofollow", rec.Header().Get("X-Robots-Tag"))
		assert.Contains(t, rec.Header().Get("Content-Disposition"), "attachment;")
		assert.Contains(t, rec.Header().Get("Content-Disposition"), "filename*=UTF-8''")
	})

	t.Run("omits profile-web-page-url when sub_base_url is unset even with untrusted Host", func(t *testing.T) {
		p := sampleActiveProfile(now)
		p.SubscriptionURL = ""
		p.PageConfig = &PageConfig{
			SupportURL:  "tg://resolve?domain=waygate_support",
			AnnounceURL: "javascript:alert(1)",
		}
		prov := &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}
		h, err := NewHandler("s", prov, WithClock(func() time.Time { return now }))
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format=clash", nil)
		req.Host = "untrusted.example.net"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Header().Get("profile-web-page-url"))
		// tg:// is valid in HTML anchor, NOT in support-url HTTP header.
		assert.Empty(t, rec.Header().Get("support-url"))
		assert.Empty(t, rec.Header().Get("announce-url"))
	})

	t.Run("rejects control chars and non-http schemes in AnnounceURL", func(t *testing.T) {
		_, err := ValidatePageConfig(PageConfig{AnnounceURL: "https://example.com/\r\nbad"})
		require.ErrorIs(t, err, ErrInvalidPageConfig)
		_, err = ValidatePageConfig(PageConfig{AnnounceURL: "tg://resolve?domain=foo"})
		require.ErrorIs(t, err, ErrInvalidPageConfig)
		_, err = ValidatePageConfig(PageConfig{AnnounceURL: "https://user:pass@example.com/"})
		require.ErrorIs(t, err, ErrInvalidPageConfig)
	})
}

func TestHWIDDeviceEnforcementAndHashing(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	rawHWID := "iphone-secret-hardware-id-12345"
	sum := sha256.Sum256([]byte(rawHWID))
	wantHash := hex.EncodeToString(sum[:])

	t.Run("warn mode emits warning header and passes only SHA-256 hash", func(t *testing.T) {
		dt := &fakeDeviceTracker{result: DeviceCheckResult{Allowed: true, Warning: WarningDeviceLimitExceeded, Count: 3, MaxCount: 2}}
		h, err := NewHandler("s", &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}, WithClock(func() time.Time { return now }), WithDeviceTracker(dt))
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format=vless", nil)
		req.Header.Set(HeaderHWID, "  "+rawHWID+"  ")
		req.Header.Set("User-Agent", "Happ/2.0\r\nBad")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, dt.calls)
		assert.Equal(t, wantHash, dt.lastHash)
		assert.Equal(t, wantHash[:8], dt.lastPrefix)
		assert.NotContains(t, dt.lastHash, rawHWID)
		assert.Equal(t, "Happ/2.0  Bad", dt.lastUA)
		assert.Equal(t, WarningDeviceLimitExceeded, rec.Header().Get(HeaderDeviceWarning))
	})

	t.Run("enforce mode rejects unbound device with 403", func(t *testing.T) {
		dt := &fakeDeviceTracker{result: DeviceCheckResult{Allowed: false, Count: 2, MaxCount: 2}}
		h, err := NewHandler("s", &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}, WithClock(func() time.Time { return now }), WithDeviceTracker(dt))
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format=vless", nil)
		req.Header.Set(HeaderHWID, rawHWID)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		require.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, WarningDeviceLimitExceeded, rec.Header().Get(HeaderDeviceWarning))
		assert.Equal(t, "noindex, nofollow", rec.Header().Get("X-Robots-Tag"))
		assert.NotContains(t, rec.Body.String(), rawHWID)
	})

	t.Run("oversized or control-char X-HWID is rejected with 400 safely", func(t *testing.T) {
		dt := &fakeDeviceTracker{result: DeviceCheckResult{Allowed: true}}
		h, err := NewHandler("s", &stubProvider{profiles: map[string]*Profile{p.SubToken: p}}, WithClock(func() time.Time { return now }), WithDeviceTracker(dt))
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/s/"+p.SubToken+"?format=vless", nil)
		req.Header.Set(HeaderHWID, "bad\x00value")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, 0, dt.calls)
	})
}
