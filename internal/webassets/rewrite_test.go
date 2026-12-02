package webassets_test

import (
	"resumetitan/internal/webassets"
	"strings"
	"testing"
	"testing/fstest"
)

func buildTestManifest(t *testing.T) *webassets.Manifest {
	t.Helper()

	fsys := fstest.MapFS{
		"index.html":                   &fstest.MapFile{Data: []byte("<!doctype html>")},
		"editor.html":                  &fstest.MapFile{Data: []byte("<!doctype html>")},
		"404.html":                     &fstest.MapFile{Data: []byte("<!doctype html>")},
		"css/base.css":                 &fstest.MapFile{Data: []byte("body{}")},
		"css/pages.css":                &fstest.MapFile{Data: []byte(".page{}")},
		"assets/favicon.svg":           &fstest.MapFile{Data: []byte("<svg/>")},
		"js/components.js":             &fstest.MapFile{Data: []byte("export {}")},
		"js/editor.js":                 &fstest.MapFile{Data: []byte("export {}")},
		"js/state.js":                  &fstest.MapFile{Data: []byte("export {}")},
		"js/format.js":                 &fstest.MapFile{Data: []byte("export {}")},
		"js/templates/professional.js": &fstest.MapFile{Data: []byte("export {}")},
		"partials/header.html":         &fstest.MapFile{Data: []byte("<header/>")},
		"mock/resume.json":             &fstest.MapFile{Data: []byte("{}")},
	}

	m, err := webassets.Build(fsys)
	if err != nil {
		t.Fatalf("Build() error: %v", err)
	}
	return m
}

func TestRewriteHTMLAttributes(t *testing.T) {
	m := buildTestManifest(t)
	hash := m.Hash()

	in := `<link rel="stylesheet" href="/css/base.css">` +
		`<script type="module" src='/js/editor.js'></script>` +
		`<link rel="icon" href="/assets/favicon.svg">`

	out := string(m.Rewrite("index.html", []byte(in)))

	for _, want := range []string{
		`href="/css/base.` + hash + `.css"`,
		`src='/js/editor.` + hash + `.js'`,
		`href="/assets/favicon.` + hash + `.svg"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestRewriteHTMLLeavesNonAssets(t *testing.T) {
	m := buildTestManifest(t)

	in := `<a href="/editor.html">editor</a>` +
		`<a href="/register.html">register</a>` +
		`<a href="#top">top</a>` +
		`<a href="/">home</a>` +
		`<img src="https://cdn.example.com/x.png">`

	out := string(m.Rewrite("index.html", []byte(in)))
	if out != in {
		t.Errorf("non-asset references were rewritten:\n got: %s\nwant: %s", out, in)
	}
}

func TestRewriteJSImports(t *testing.T) {
	m := buildTestManifest(t)
	hash := m.Hash()

	tests := []struct {
		name string
		file string
		in   string
		want string
	}{
		{
			name: "same directory",
			file: "js/editor.js",
			in:   `import { getResume } from "./state.js";`,
			want: `import { getResume } from "./state.` + hash + `.js";`,
		},
		{
			name: "parent directory",
			file: "js/templates/professional.js",
			in:   `import { formatDate } from "../format.js";`,
			want: `import { formatDate } from "../format.` + hash + `.js";`,
		},
		{
			name: "unknown sibling left alone",
			file: "js/editor.js",
			in:   `import { x } from "./missing.js";`,
			want: `import { x } from "./missing.js";`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(m.Rewrite(tt.file, []byte(tt.in)))
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRewriteJSAssetLiterals(t *testing.T) {
	m := buildTestManifest(t)
	hash := m.Hash()

	tests := []struct {
		name string
		file string
		in   string
		want string
	}{
		{
			name: "partial fetch",
			file: "js/components.js",
			in:   `loadFragment("/partials/header.html");`,
			want: `loadFragment("/partials/header.` + hash + `.html");`,
		},
		{
			name: "mock default",
			file: "js/state.js",
			in:   `url = "/mock/resume.json"`,
			want: `url = "/mock/resume.` + hash + `.json"`,
		},
		{
			name: "single quoted",
			file: "js/editor.js",
			in:   `const u = '/css/base.css';`,
			want: `const u = '/css/base.` + hash + `.css';`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(m.Rewrite(tt.file, []byte(tt.in)))
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRewriteJSLeavesNonAssets(t *testing.T) {
	m := buildTestManifest(t)

	in := `const page = "/index.html"; const msg = "hello"; const ext = "https://x";`

	out := string(m.Rewrite("js/editor.js", []byte(in)))
	if out != in {
		t.Errorf("non-asset strings were rewritten:\n got: %s\nwant: %s", out, in)
	}
}

func TestRewriteJSDoesNotCorruptNestedQuotes(t *testing.T) {
	m := buildTestManifest(t)

	// A single-quoted JS string containing double-quoted HTML: the page
	// reference must be left alone and the outer literal must stay intact.
	in := `this.innerHTML = '<a href="/index.html">Home</a>';`

	out := string(m.Rewrite("js/components.js", []byte(in)))
	if out != in {
		t.Errorf("nested quotes were corrupted:\n got: %s\nwant: %s", out, in)
	}
}

func TestRewriteIgnoresOtherFiles(t *testing.T) {
	m := buildTestManifest(t)

	in := `{"link":"/css/base.css"}`

	out := string(m.Rewrite("mock/resume.json", []byte(in)))
	if out != in {
		t.Errorf("non-HTML/JS file was rewritten:\n got: %s\nwant: %s", out, in)
	}
}

func TestRewriteEdgeCases(t *testing.T) {
	m := buildTestManifest(t)

	tests := []struct {
		name string
		file string
		in   string
	}{
		{"html without attributes", "index.html", "plain text, no links"},
		{"empty attribute value", "index.html", `<a href="">x</a>`},
		{"query string left alone", "index.html", `<link href="/css/base.css?v=1">`},
		{"escaped js literal", "js/editor.js", `const s = "a\b";`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(m.Rewrite(tt.file, []byte(tt.in)))
			if got != tt.in {
				t.Errorf("got %q, want %q", got, tt.in)
			}
		})
	}
}
