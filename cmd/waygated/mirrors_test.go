package main

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHardenedACMEHTTPClientBlocksSSRFAndRedirects(t *testing.T) {
	t.Parallel()

	client := newHardenedACMEHTTPClient(5 * time.Second)
	require.NotNil(t, client)
	assert.Equal(t, 5*time.Second, client.Timeout)

	tr, ok := client.Transport.(*http.Transport)
	require.True(t, ok, "expected *http.Transport")
	assert.Nil(t, tr.Proxy, "ACME HTTP client must ignore environment proxy variables")
	require.NotNil(t, tr.TLSClientConfig)
	assert.GreaterOrEqual(t, tr.TLSClientConfig.MinVersion, uint16(tls.VersionTLS12))

	// 1. Loopback target MUST be blocked by dial-time public IP validation.
	loopSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer loopSrv.Close()

	resp, err := client.Get(loopSrv.URL)
	if resp != nil {
		_ = resp.Body.Close()
	}
	require.Error(t, err, "hardened ACME client must block loopback SSRF target")

	// 2. Private RFC 1918 target MUST be blocked before connecting.
	respPriv, err := client.Get("https://10.250.0.1/directory")
	if respPriv != nil {
		_ = respPriv.Body.Close()
	}
	require.Error(t, err, "hardened ACME client must block private RFC 1918 target")

	// 3. CheckRedirect MUST refuse HTTP redirects fail-closed.
	require.NotNil(t, client.CheckRedirect)
	req, err := http.NewRequest(http.MethodGet, "https://acme.example.com/redirected", nil)
	require.NoError(t, err)
	prev, err := http.NewRequest(http.MethodGet, "https://acme.example.com/directory", nil)
	require.NoError(t, err)
	require.Error(t, client.CheckRedirect(req, []*http.Request{prev}))
}
