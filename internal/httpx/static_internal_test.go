package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestStaticHandlerServesAsset(t *testing.T) {
	assets := fstest.MapFS{
		"hello.txt": &fstest.MapFile{Data: []byte("hello")},
		"404.html":  &fstest.MapFile{Data: []byte("<html>nope</html>")},
	}

	rec := httptest.NewRecorder()
	StaticHandler(assets).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/hello.txt", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Body.String(); got != "hello" {
		t.Errorf("body = %q, want %q", got, "hello")
	}
}

func TestStaticHandlerServesNotFoundPage(t *testing.T) {
	assets := fstest.MapFS{
		"404.html": &fstest.MapFile{Data: []byte("<html>nope</html>")},
	}

	rec := httptest.NewRecorder()
	StaticHandler(assets).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/html; charset=utf-8", ct)
	}
	if got := rec.Body.String(); got != "<html>nope</html>" {
		t.Errorf("body = %q, want the 404 page", got)
	}
}

func TestStaticHandlerNotFoundFallbackWhenPageMissing(t *testing.T) {
	// Without a 404.html the handler must fall back to http.NotFound and
	// return immediately, without a superfluous WriteHeader.
	assets := fstest.MapFS{
		"hello.txt": &fstest.MapFile{Data: []byte("hello")},
	}

	rec := httptest.NewRecorder()
	StaticHandler(assets).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestServeNotFoundWriteFailureDoesNotPanic(t *testing.T) {
	assets := fstest.MapFS{
		"404.html": &fstest.MapFile{Data: []byte("<html>nope</html>")},
	}

	w := &failingWriter{}
	serveNotFound(w, httptest.NewRequest(http.MethodGet, "/missing", nil), assets)

	if w.status != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.status, http.StatusNotFound)
	}
}
