package webassets_test

import "testing"

func TestManifestIsPage(t *testing.T) {
	m := buildTestManifest(t)

	tests := []struct {
		path string
		want bool
	}{
		{"index.html", true},
		{"editor.html", true},
		{"404.html", true},
		{"css/base.css", false},
		{"js/editor.js", false},
		{"partials/header.html", false},
		{"mock/resume.json", false},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := m.IsPage(tt.path); got != tt.want {
				t.Errorf("IsPage(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestManifestOriginalRoundTrip(t *testing.T) {
	m := buildTestManifest(t)

	logicals := []string{"css/base.css", "js/editor.js", "partials/header.html", "mock/resume.json"}
	for _, logical := range logicals {
		t.Run(logical, func(t *testing.T) {
			hashed, ok := m.Hashed(logical)
			if !ok {
				t.Fatalf("Hashed(%q) not found", logical)
			}

			orig, ok := m.Original(hashed)
			if !ok {
				t.Fatalf("Original(%q) not found", hashed)
			}
			if orig != logical {
				t.Errorf("Original(%q) = %q, want %q", hashed, orig, logical)
			}
		})
	}

	if _, ok := m.Original("css/base.css"); ok {
		t.Error("Original accepted an unhashed logical path")
	}
}
