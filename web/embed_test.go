package web_test

import (
	"resumetitan/internal/webassets"
	"resumetitan/web"
	"testing"
)

// TestEmbeddedAssetsBuild is a smoke test over the real embed.FS: it proves
// the manifest can be built from what actually ships in the binary, so the
// static handler in main.go cannot fail at startup for a wiring reason.
func TestEmbeddedAssetsBuild(t *testing.T) {
	m, err := webassets.Build(web.Files)
	if err != nil {
		t.Fatalf("Build(web.Files) error: %v", err)
	}

	for _, page := range []string{"index.html", "editor.html", "dashboard.html", "404.html"} {
		if !m.IsPage(page) {
			t.Errorf("%q was not classified as a page", page)
		}
	}

	for _, asset := range []string{"css/base.css", "js/editor.js", "partials/header.html", "mock/resume.json"} {
		if _, ok := m.Hashed(asset); !ok {
			t.Errorf("%q was not classified as an asset", asset)
		}
	}
}
