package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSPAHandler_CompressionNegotiationAndCaching(t *testing.T) {
	t.Parallel()
	largeJS := strings.Repeat("export function waygateSamplePayload() { return 'compressed-asset'; }\n", 20)
	largeHTML := "<!doctype html><html><head><title>Waygate</title></head><body>" + strings.Repeat("<div>Waygate SPA</div>", 25) + "</body></html>"
	fakeBrJS := []byte("fake-brotli-payload")
	woffBytes := bytes.Repeat([]byte{0x77, 0x4f, 0x46, 0x32, 0x01, 0x02}, 100)

	fsys := fstest.MapFS{
		"index.html":            {Data: []byte(largeHTML)},
		"assets/app-123.js":     {Data: []byte(largeJS)},
		"assets/app-123.js.br":  {Data: fakeBrJS},
		"assets/font-123.woff2": {Data: woffBytes},
	}
	h := newSPAHandler(fsys)

	t.Run("serves precompressed brotli when accepted and available", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/assets/app-123.js", nil)
		req.Header.Set("Accept-Encoding", "gzip, deflate, br")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "br", rec.Header().Get("Content-Encoding"))
		assert.Equal(t, "Accept-Encoding", rec.Header().Get("Vary"))
		assert.Contains(t, rec.Header().Get("Cache-Control"), "immutable")
		assert.Equal(t, fakeBrJS, rec.Body.Bytes())
		assert.Contains(t, rec.Header().Get("ETag"), "-br\"")
	})

	t.Run("serves on-the-fly cached gzip when client accepts gzip", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/assets/app-123.js", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "gzip", rec.Header().Get("Content-Encoding"))
		assert.Equal(t, "Accept-Encoding", rec.Header().Get("Vary"))
		assert.Contains(t, rec.Header().Get("ETag"), "-gzip\"")
		assert.Less(t, rec.Body.Len(), len(largeJS))

		gr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
		require.NoError(t, err)
		defer func() { _ = gr.Close() }()
		decoded, err := io.ReadAll(gr)
		require.NoError(t, err)
		assert.Equal(t, largeJS, string(decoded))
	})

	t.Run("respects q-values and q=0 opt-out", func(t *testing.T) {
		reqPreferGzip := httptest.NewRequest(http.MethodGet, "/assets/app-123.js", nil)
		reqPreferGzip.Header.Set("Accept-Encoding", "br;q=0.4, gzip;q=0.9")
		recPreferGzip := httptest.NewRecorder()
		h.ServeHTTP(recPreferGzip, reqPreferGzip)
		require.Equal(t, http.StatusOK, recPreferGzip.Code)
		assert.Equal(t, "gzip", recPreferGzip.Header().Get("Content-Encoding"))

		reqDisabled := httptest.NewRequest(http.MethodGet, "/assets/app-123.js", nil)
		reqDisabled.Header.Set("Accept-Encoding", "br;q=0, gzip;q=0")
		recDisabled := httptest.NewRecorder()
		h.ServeHTTP(recDisabled, reqDisabled)
		require.Equal(t, http.StatusOK, recDisabled.Code)
		assert.Empty(t, recDisabled.Header().Get("Content-Encoding"))
		assert.Equal(t, "Accept-Encoding", recDisabled.Header().Get("Vary"))
		assert.Equal(t, largeJS, recDisabled.Body.String())
	})

	t.Run("returns 304 Not Modified on matching ETag with security and vary headers", func(t *testing.T) {
		req1 := httptest.NewRequest(http.MethodGet, "/login", nil)
		req1.Header.Set("Accept-Encoding", "gzip")
		rec1 := httptest.NewRecorder()
		h.ServeHTTP(rec1, req1)
		require.Equal(t, http.StatusOK, rec1.Code)
		etag := rec1.Header().Get("ETag")
		require.NotEmpty(t, etag)
		assert.Equal(t, "no-cache", rec1.Header().Get("Cache-Control"))
		assert.Equal(t, "gzip", rec1.Header().Get("Content-Encoding"))

		req2 := httptest.NewRequest(http.MethodGet, "/login", nil)
		req2.Header.Set("Accept-Encoding", "gzip")
		req2.Header.Set("If-None-Match", etag)
		rec2 := httptest.NewRecorder()
		h.ServeHTTP(rec2, req2)
		require.Equal(t, http.StatusNotModified, rec2.Code)
		assert.Empty(t, rec2.Body.Bytes())
		assert.Equal(t, etag, rec2.Header().Get("ETag"))
		assert.Equal(t, "Accept-Encoding", rec2.Header().Get("Vary"))
		assert.Equal(t, spaContentSecurityPolicy, rec2.Header().Get("Content-Security-Policy"))
	})

	t.Run("handles HEAD requests with compressed Content-Length and empty body", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodHead, "/assets/app-123.js", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "gzip", rec.Header().Get("Content-Encoding"))
		assert.Empty(t, rec.Body.Bytes())
		assert.NotEmpty(t, rec.Header().Get("Content-Length"))
	})

	t.Run("does not compress already-compressed woff2 fonts", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/assets/font-123.woff2", nil)
		req.Header.Set("Accept-Encoding", "br, gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Header().Get("Content-Encoding"))
		assert.Equal(t, woffBytes, rec.Body.Bytes())
	})

	t.Run("blocks direct access to compressed sidecar files", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/assets/app-123.js.br", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		require.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("preserves Content-Type for compressed json/txt/ico assets and negotiates multi-header Accept-Encoding", func(t *testing.T) {
		largeJSON := `{"name":"waygate","items":[` + strings.Repeat(`"entry",`, 60) + `"end"]}`
		largeTxt := strings.Repeat("User-agent: *\nDisallow: /api/\n", 20)
		fakeBrManifest := []byte("br-manifest-bytes")
		extFS := fstest.MapFS{
			"manifest.json":    {Data: []byte(largeJSON)},
			"manifest.json.br": {Data: fakeBrManifest},
			"robots.txt":       {Data: []byte(largeTxt)},
			"favicon.ico":      {Data: bytes.Repeat([]byte{0x00, 0x00, 0x01, 0x00}, 128)},
		}
		extHandler := newSPAHandler(extFS)

		// Multiple Accept-Encoding header lines must all be inspected when negotiating br/gzip.
		reqJSON := httptest.NewRequest(http.MethodGet, "/manifest.json", nil)
		reqJSON.Header.Add("Accept-Encoding", "deflate")
		reqJSON.Header.Add("Accept-Encoding", "br")
		recJSON := httptest.NewRecorder()
		extHandler.ServeHTTP(recJSON, reqJSON)
		require.Equal(t, http.StatusOK, recJSON.Code)
		assert.Equal(t, "br", recJSON.Header().Get("Content-Encoding"))
		assert.Equal(t, fakeBrManifest, recJSON.Body.Bytes())
		assert.True(t, strings.HasPrefix(recJSON.Header().Get("Content-Type"), "application/json"), "got %q", recJSON.Header().Get("Content-Type"))

		reqTxt := httptest.NewRequest(http.MethodGet, "/robots.txt", nil)
		reqTxt.Header.Add("Accept-Encoding", "identity")
		reqTxt.Header.Add("Accept-Encoding", "gzip")
		recTxt := httptest.NewRecorder()
		extHandler.ServeHTTP(recTxt, reqTxt)
		require.Equal(t, http.StatusOK, recTxt.Code)
		assert.Equal(t, "gzip", recTxt.Header().Get("Content-Encoding"))
		assert.True(t, strings.HasPrefix(recTxt.Header().Get("Content-Type"), "text/plain"), "got %q", recTxt.Header().Get("Content-Type"))

		// Verify distroless fallback table directly (independent of host /etc/mime.types).
		assert.Equal(t, "application/json; charset=utf-8", fallbackAssetContentType(".json"))
		assert.Equal(t, "text/plain; charset=utf-8", fallbackAssetContentType(".txt"))
		assert.Equal(t, "image/x-icon", fallbackAssetContentType(".ico"))
		assert.Equal(t, "text/plain; charset=utf-8", resolveAssetContentType("custom.unknownext", []byte("plain text body")))
	})

	t.Run("serves pre-paint theme-init.js cleanly under strict CSP", func(t *testing.T) {
		scriptBytes, err := os.ReadFile("../../web/public/theme-init.js")
		require.NoError(t, err)
		themeFS := fstest.MapFS{
			"index.html":    {Data: []byte("<!doctype html><html><head><script src=\"/theme-init.js\"></script></head><body></body></html>")},
			"theme-init.js": {Data: scriptBytes},
		}
		themeHandler := newSPAHandler(themeFS)

		req := httptest.NewRequest(http.MethodGet, "/theme-init.js", nil)
		rec := httptest.NewRecorder()
		themeHandler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.True(t, strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript"), "got %q", rec.Header().Get("Content-Type"))
		assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
		assert.Equal(t, spaContentSecurityPolicy, rec.Header().Get("Content-Security-Policy"))
		assert.Contains(t, spaContentSecurityPolicy, "script-src 'self';")
		assert.Equal(t, string(scriptBytes), rec.Body.String())
	})
}
