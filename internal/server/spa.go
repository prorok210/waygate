package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	spaContentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'"
	spaMinCompressBytes      = 256
)

type spaAssetEntry struct {
	raw      []byte
	gzipData []byte
	brData   []byte
	rawETag  string
	gzipETag string
	brETag   string
	modTime  time.Time
	size     int64
	compress bool
}

type spaHandler struct {
	fsys  fs.FS
	cache sync.Map // map[string]*spaAssetEntry
}

func newSPAHandler(fsys fs.FS) http.Handler {
	return &spaHandler{fsys: fsys}
}

func (h *spaHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setBaseSecurityHeaders(w.Header())
	w.Header().Set("Content-Security-Policy", spaContentSecurityPolicy)

	// Never serve SPA assets for /api or /api/* (belt-and-suspenders guard).
	if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
		return
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if h.fsys == nil {
		writeSPAMissingAssets(w, r)
		return
	}

	if hasSPAPathTraversal(r.URL) {
		http.NotFound(w, r)
		return
	}

	cleaned := path.Clean("/" + r.URL.Path)
	rel := strings.TrimPrefix(cleaned, "/")

	if rel != "" {
		if isCompressedSidecarPath(rel) {
			http.NotFound(w, r)
			return
		}
		if ok := h.tryServeFile(w, r, rel); ok {
			return
		}
		// Missing static asset paths (e.g. /assets/missing.js or *.css) return 404 rather than HTML.
		if strings.HasPrefix(rel, "assets/") || path.Ext(rel) != "" {
			http.NotFound(w, r)
			return
		}
	}

	h.serveIndex(w, r)
}

func writeSPAMissingAssets(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	if r.Method == http.MethodGet {
		_, _ = w.Write([]byte("Web UI assets are not embedded in this build.\n"))
	}
}

func hasSPAPathTraversal(u *url.URL) bool {
	if strings.Contains(u.Path, "..") || strings.ContainsRune(u.Path, '\\') || strings.ContainsRune(u.Path, '\x00') {
		return true
	}
	rawLower := strings.ToLower(u.RawPath)
	return strings.Contains(u.RawPath, "..") || strings.Contains(rawLower, "%2e") || strings.Contains(rawLower, "%5c")
}

func isCompressedSidecarPath(rel string) bool {
	lower := strings.ToLower(rel)
	return strings.HasSuffix(lower, ".br") || strings.HasSuffix(lower, ".gz")
}

func isCompressibleAsset(rel string) bool {
	switch strings.ToLower(path.Ext(rel)) {
	case ".html", ".htm", ".js", ".mjs", ".css", ".svg", ".json", ".txt", ".xml", ".wasm", ".ico":
		return true
	default:
		return false
	}
}

func fallbackAssetContentType(ext string) string {
	switch strings.ToLower(ext) {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".json", ".webmanifest":
		return "application/json; charset=utf-8"
	case ".txt":
		return "text/plain; charset=utf-8"
	case ".xml":
		return "application/xml; charset=utf-8"
	case ".ico":
		return "image/x-icon"
	case ".wasm":
		return "application/wasm"
	case ".woff2":
		return "font/woff2"
	default:
		return ""
	}
}

func resolveAssetContentType(rel string, raw []byte) string {
	ext := path.Ext(rel)
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	if ct := fallbackAssetContentType(ext); ct != "" {
		return ct
	}
	return http.DetectContentType(raw)
}

func (h *spaHandler) loadAsset(rel string) (*spaAssetEntry, string, bool) {
	f, err := h.fsys.Open(rel)
	if err != nil {
		return nil, "", false
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return nil, "", false
	}

	if cached, ok := h.cache.Load(rel); ok {
		entry, valid := cached.(*spaAssetEntry)
		if valid && entry.size == info.Size() && entry.modTime.Equal(info.ModTime()) {
			return entry, info.Name(), true
		}
	}

	data, err := io.ReadAll(f)
	if err != nil {
		return nil, "", false
	}

	entry := h.buildAssetEntry(rel, data, info)
	h.cache.Store(rel, entry)
	return entry, info.Name(), true
}

func (h *spaHandler) buildAssetEntry(rel string, data []byte, info fs.FileInfo) *spaAssetEntry {
	sum := sha256.Sum256(data)
	tagHash := hex.EncodeToString(sum[:12])
	entry := &spaAssetEntry{
		raw:      data,
		rawETag:  `W/"` + tagHash + `"`,
		modTime:  info.ModTime(),
		size:     info.Size(),
		compress: isCompressibleAsset(rel),
	}
	if !entry.compress {
		return entry
	}

	if brData, ok := h.readOptionalSidecar(rel + ".br"); ok && len(brData) < len(data) {
		entry.brData = brData
		entry.brETag = `W/"` + tagHash + `-br"`
	}
	if gzData, ok := h.readOptionalSidecar(rel + ".gz"); ok && len(gzData) < len(data) {
		entry.gzipData = gzData
		entry.gzipETag = `W/"` + tagHash + `-gzip"`
	} else if len(data) >= spaMinCompressBytes {
		if gzData, err := compressGzip(data); err == nil && len(gzData) < len(data) {
			entry.gzipData = gzData
			entry.gzipETag = `W/"` + tagHash + `-gzip"`
		}
	}
	return entry
}

func (h *spaHandler) readOptionalSidecar(rel string) ([]byte, bool) {
	f, err := h.fsys.Open(rel)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil || info.IsDir() || info.Size() <= 0 {
		return nil, false
	}
	data, err := io.ReadAll(f)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	return data, true
}

func compressGzip(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := gw.Write(data); err != nil {
		_ = gw.Close()
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func negotiateEncoding(acceptHeader string, hasBr, hasGzip bool) string {
	if (!hasBr && !hasGzip) || strings.TrimSpace(acceptHeader) == "" {
		return ""
	}
	brQ, brExplicit := encodingQuality(acceptHeader, "br")
	gzQ, gzExplicit := encodingQuality(acceptHeader, "gzip")
	starQ, starExplicit := encodingQuality(acceptHeader, "*")

	effBr := brQ
	if !brExplicit && starExplicit {
		effBr = starQ
	}
	effGz := gzQ
	if !gzExplicit && starExplicit {
		effGz = starQ
	}

	if !hasBr {
		effBr = 0
	}
	if !hasGzip {
		effGz = 0
	}

	if effBr <= 0 && effGz <= 0 {
		return ""
	}
	if effBr >= effGz {
		return "br"
	}
	return "gzip"
}

func encodingQuality(header, target string) (float64, bool) {
	found := false
	best := 0.0
	for _, part := range strings.Split(header, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		name, q := parseEncodingItem(item)
		if name != target {
			continue
		}
		if !found || q > best {
			best = q
			found = true
		}
	}
	return best, found
}

func parseEncodingItem(item string) (string, float64) {
	parts := strings.Split(item, ";")
	name := strings.ToLower(strings.TrimSpace(parts[0]))
	q := 1.0
	for _, param := range parts[1:] {
		kv := strings.SplitN(strings.TrimSpace(param), "=", 2)
		if len(kv) != 2 || !strings.EqualFold(strings.TrimSpace(kv[0]), "q") {
			continue
		}
		parsed, err := strconv.ParseFloat(strings.TrimSpace(kv[1]), 64)
		if err != nil || parsed < 0 {
			return name, 0
		}
		if parsed > 1 {
			parsed = 1
		}
		q = parsed
	}
	return name, q
}

func (h *spaHandler) writeAssetResponse(w http.ResponseWriter, r *http.Request, rel, name string, entry *spaAssetEntry) {
	if rel == "index.html" {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	} else {
		if strings.HasPrefix(rel, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if ct := resolveAssetContentType(rel, entry.raw); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
	}

	payload := entry.raw
	etag := entry.rawETag
	encoding := ""
	if entry.compress {
		w.Header().Add("Vary", "Accept-Encoding")
		acceptEncoding := strings.Join(r.Header.Values("Accept-Encoding"), ",")
		switch negotiateEncoding(acceptEncoding, len(entry.brData) > 0, len(entry.gzipData) > 0) {
		case "br":
			payload = entry.brData
			etag = entry.brETag
			encoding = "br"
			w.Header().Set("Content-Encoding", "br")
		case "gzip":
			payload = entry.gzipData
			etag = entry.gzipETag
			encoding = "gzip"
			w.Header().Set("Content-Encoding", "gzip")
		}
	}

	w.Header().Set("ETag", etag)
	if encoding != "" && r.Header.Get("Range") == "" {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	}
	http.ServeContent(w, r, name, entry.modTime, bytes.NewReader(payload))
}

func (h *spaHandler) tryServeFile(w http.ResponseWriter, r *http.Request, rel string) bool {
	entry, name, ok := h.loadAsset(rel)
	if !ok {
		return false
	}
	h.writeAssetResponse(w, r, rel, name, entry)
	return true
}

func (h *spaHandler) serveIndex(w http.ResponseWriter, r *http.Request) {
	entry, _, ok := h.loadAsset("index.html")
	if !ok {
		http.NotFound(w, r)
		return
	}
	h.writeAssetResponse(w, r, "index.html", "index.html", entry)
}
