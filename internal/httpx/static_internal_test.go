package httpx

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path"
	"resumetitan/internal/webassets"
	"strings"
	"testing"
	"testing/fstest"
)

func staticTestFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte(
			`<link rel="stylesheet" href="/css/base.css">` +
				`<script type="module" src="/js/app.js"></script>`,
		)},
		"editor.html":  &fstest.MapFile{Data: []byte(`<link rel="stylesheet" href="/css/base.css">`)},
		"404.html":     &fstest.MapFile{Data: []byte(`<a href="/css/base.css">missing</a>`)},
		"css/base.css": &fstest.MapFile{Data: []byte("body{}")},
		"js/app.js":    &fstest.MapFile{Data: []byte(`import "./state.js";`)},
		"js/state.js":  &fstest.MapFile{Data: []byte("export {}")},
	}
}

func newStaticHandler(t *testing.T, fsys fs.FS) (http.Handler, *webassets.Manifest) {
	t.Helper()

	m, err := webassets.Build(fsys)
	if err != nil {
		t.Fatalf("Build() error: %v", err)
	}
	h, err := NewStaticHandler(fsys)
	if err != nil {
		t.Fatalf("NewStaticHandler() error: %v", err)
	}
	return h, m
}

func TestStaticHandlerServesPageNoCache(t *testing.T) {
	h, m := newStaticHandler(t, staticTestFS())

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheNoCache {
		t.Errorf("Cache-Control = %q, want %q", got, cacheNoCache)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/html; charset=utf-8", got)
	}

	body := rec.Body.String()
	hashedCSS, _ := m.Hashed("css/base.css")
	hashedJS, _ := m.Hashed("js/app.js")
	if !strings.Contains(body, `href="/`+hashedCSS+`"`) {
		t.Errorf("page did not reference hashed CSS:\n%s", body)
	}
	if !strings.Contains(body, `src="/`+hashedJS+`"`) {
		t.Errorf("page did not reference hashed JS:\n%s", body)
	}
	if strings.Contains(body, `href="/css/base.css"`) {
		t.Errorf("page still references the unhashed CSS URL:\n%s", body)
	}
	if strings.Contains(body, `src="/js/app.js"`) {
		t.Errorf("page still references the unhashed JS URL:\n%s", body)
	}
}

func TestStaticHandlerServesHashedAssetImmutable(t *testing.T) {
	h, m := newStaticHandler(t, staticTestFS())
	hashed, ok := m.Hashed("css/base.css")
	if !ok {
		t.Fatal("css/base.css not in manifest")
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/"+hashed, nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheImmutable {
		t.Errorf("Cache-Control = %q, want %q", got, cacheImmutable)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/css; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/css; charset=utf-8", got)
	}
	if got := rec.Body.String(); got != "body{}" {
		t.Errorf("body = %q, want %q", got, "body{}")
	}
}

func TestStaticHandlerRewritesHashedJS(t *testing.T) {
	h, m := newStaticHandler(t, staticTestFS())
	hashedApp, _ := m.Hashed("js/app.js")
	hashedState, _ := m.Hashed("js/state.js")

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/"+hashedApp, nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheImmutable {
		t.Errorf("Cache-Control = %q, want %q", got, cacheImmutable)
	}
	want := `import "./` + path.Base(hashedState) + `";`
	if !strings.Contains(rec.Body.String(), want) {
		t.Errorf("hashed JS body missing %q:\n%s", want, rec.Body.String())
	}
}

func TestStaticHandlerServesUnhashedAssetNoCache(t *testing.T) {
	h, _ := newStaticHandler(t, staticTestFS())

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/css/base.css", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheNoCache {
		t.Errorf("Cache-Control = %q, want %q", got, cacheNoCache)
	}
	if got := rec.Body.String(); got != "body{}" {
		t.Errorf("body = %q, want %q", got, "body{}")
	}
}

func TestStaticHandlerUnknownServes404Page(t *testing.T) {
	h, m := newStaticHandler(t, staticTestFS())

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheNoCache {
		t.Errorf("Cache-Control = %q, want %q", got, cacheNoCache)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/html; charset=utf-8", got)
	}

	hashedCSS, _ := m.Hashed("css/base.css")
	if !strings.Contains(rec.Body.String(), `href="/`+hashedCSS+`"`) {
		t.Errorf("404 page did not reference hashed CSS:\n%s", rec.Body.String())
	}
}

func TestStaticHandlerMissing404FallsBack(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":   &fstest.MapFile{Data: []byte("<html>")},
		"css/base.css": &fstest.MapFile{Data: []byte("body{}")},
	}
	h, _ := newStaticHandler(t, fsys)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestStaticHandlerPageETagAnd304(t *testing.T) {
	h, _ := newStaticHandler(t, staticTestFS())

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("ETag is empty")
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("If-None-Match", etag)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req)

	if rec2.Code != http.StatusNotModified {
		t.Errorf("status = %d, want %d", rec2.Code, http.StatusNotModified)
	}
	if rec2.Body.Len() != 0 {
		t.Errorf("304 body = %q, want empty", rec2.Body.String())
	}
}

func TestContentType(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"index.html", "text/html; charset=utf-8"},
		{"css/base.css", "text/css; charset=utf-8"},
		{"js/app.js", "text/javascript; charset=utf-8"},
		{"mock/resume.json", "application/json"},
		{"assets/favicon.svg", "image/svg+xml"},
		{"unknown.zzz", "application/octet-stream"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := contentType(tt.path); got != tt.want {
				t.Errorf("contentType(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}
