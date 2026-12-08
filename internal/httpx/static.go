package httpx

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"resumetitan/internal/webassets"
	"strings"
)

const (
	cacheImmutable = "public, max-age=31536000, immutable"
	cacheNoCache   = "no-cache"
)

// staticHandler serves the embedded frontend. Hashed asset URLs are cached
// immutably; pages and unhashed URLs revalidate.
type staticHandler struct {
	fsys     fs.FS
	manifest *webassets.Manifest
}

// NewStaticHandler builds the asset manifest from fsys and returns a handler
// that serves the frontend with hashed-asset caching.
func NewStaticHandler(fsys fs.FS) (http.Handler, error) {
	m, err := webassets.Build(fsys)
	if err != nil {
		return nil, err
	}
	return &staticHandler{fsys: fsys, manifest: m}, nil
}

func (h *staticHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/")
	if p == "" {
		p = "index.html"
	}

	switch {
	case h.manifest.IsPage(p):
		h.servePage(w, r, p)
	case h.isHashedAsset(p):
		h.serveHashedAsset(w, r, p)
	case h.isLogicalAsset(p):
		// Reached directly by its unhashed name, so it cannot be cached
		// immutably: the URL will not change when the content does.
		h.serveAsset(w, r, p, cacheNoCache)
	default:
		h.serveNotFound(w, r)
	}
}

func (h *staticHandler) isHashedAsset(p string) bool {
	_, ok := h.manifest.Original(p)
	return ok
}

func (h *staticHandler) isLogicalAsset(p string) bool {
	_, ok := h.manifest.Hashed(p)
	return ok
}

// servePage serves a rewritten HTML page with no-cache and a content ETag so
// revalidation can return 304.
func (h *staticHandler) servePage(w http.ResponseWriter, r *http.Request, p string) {
	content, err := fs.ReadFile(h.fsys, p)
	if err != nil {
		h.serveNotFound(w, r)
		return
	}

	body := h.manifest.Rewrite(p, content)
	etag := etagFor(body)

	w.Header().Set("Cache-Control", cacheNoCache)
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", contentType(p))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (h *staticHandler) serveHashedAsset(w http.ResponseWriter, r *http.Request, hashedPath string) {
	logical, ok := h.manifest.Original(hashedPath)
	if !ok {
		h.serveNotFound(w, r)
		return
	}
	h.serveAsset(w, r, logical, cacheImmutable)
}

func (h *staticHandler) serveAsset(w http.ResponseWriter, r *http.Request, logical, cacheControl string) {
	content, err := fs.ReadFile(h.fsys, logical)
	if err != nil {
		h.serveNotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", contentType(logical))
	w.Header().Set("Cache-Control", cacheControl)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(h.manifest.Rewrite(logical, content))
}

func (h *staticHandler) serveNotFound(w http.ResponseWriter, r *http.Request) {
	page, err := fs.ReadFile(h.fsys, "404.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", contentType("404.html"))
	w.Header().Set("Cache-Control", cacheNoCache)
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write(h.manifest.Rewrite("404.html", page))
}

// etagFor derives a weak-enough validator from the served bytes.
func etagFor(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

func contentType(p string) string {
	switch strings.ToLower(path.Ext(p)) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".json":
		return "application/json"
	case ".svg":
		return "image/svg+xml"
	default:
		if t := mime.TypeByExtension(path.Ext(p)); t != "" {
			return t
		}
		return "application/octet-stream"
	}
}
