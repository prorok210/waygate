package server

import (
	"bytes"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
)

const spaContentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'"

type spaHandler struct {
	fsys fs.FS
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

func (h *spaHandler) tryServeFile(w http.ResponseWriter, r *http.Request, rel string) bool {
	f, err := h.fsys.Open(rel)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return false
	}

	data, err := io.ReadAll(f)
	if err != nil {
		return false
	}

	if rel == "index.html" {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	} else {
		if strings.HasPrefix(rel, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if ct := mime.TypeByExtension(path.Ext(rel)); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
	}

	http.ServeContent(w, r, info.Name(), info.ModTime(), bytes.NewReader(data))
	return true
}

func (h *spaHandler) serveIndex(w http.ResponseWriter, r *http.Request) {
	f, err := h.fsys.Open("index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	data, err := io.ReadAll(f)
	if err != nil {
		http.Error(w, "failed to read web UI index", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	http.ServeContent(w, r, "index.html", info.ModTime(), bytes.NewReader(data))
}
