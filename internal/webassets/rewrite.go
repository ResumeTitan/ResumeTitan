package webassets

import (
	"path"
	"regexp"
	"strings"
)

// htmlAttrRe matches a quoted href or src attribute. The leading group keeps
// data-src style attributes from matching: an attribute must follow whitespace,
// a tag close, or the start of the document.
var htmlAttrRe = regexp.MustCompile(`(?:^|[\s>])(href|src)(\s*=\s*)("[^"]*"|'[^']*')`)

// jsStringRe matches a single- or double-quoted JavaScript string literal,
// tolerating backslash escapes so an escaped quote does not end the match.
var jsStringRe = regexp.MustCompile(`"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'`)

// Rewrite returns content with references to known assets replaced by their
// hashed paths. filePath is the logical path of the file being rewritten
// (for example "js/editor.js") and is used to resolve relative references; it
// must be the original path, not a hashed one.
func (m *Manifest) Rewrite(filePath string, content []byte) []byte {
	switch path.Ext(filePath) {
	case ".html":
		return []byte(m.rewriteHTML(filePath, string(content)))
	case ".js":
		return []byte(m.rewriteJS(filePath, string(content)))
	default:
		return content
	}
}

func (m *Manifest) rewriteHTML(file, content string) string {
	matches := htmlAttrRe.FindAllStringSubmatchIndex(content, -1)
	if len(matches) == 0 {
		return content
	}

	var b strings.Builder
	b.Grow(len(content))

	last := 0
	for _, idx := range matches {
		// idx[6:8] is the quoted attribute value, including its quotes.
		valStart, valEnd := idx[6], idx[7]
		b.WriteString(content[last:valStart])

		quoted := content[valStart:valEnd]
		quote := quoted[0]
		if inner, ok := m.rewriteRef(file, quoted[1:len(quoted)-1]); ok {
			b.WriteByte(quote)
			b.WriteString(inner)
			b.WriteByte(quote)
		} else {
			b.WriteString(quoted)
		}
		last = valEnd
	}

	b.WriteString(content[last:])
	return b.String()
}

func (m *Manifest) rewriteJS(file, content string) string {
	return jsStringRe.ReplaceAllStringFunc(content, func(lit string) string {
		quote := lit[0]
		inner := lit[1 : len(lit)-1]

		// Escaped content is never a plain asset path.
		if strings.ContainsRune(inner, '\\') {
			return lit
		}

		rewritten, ok := m.rewriteRef(file, inner)
		if !ok {
			return lit
		}

		return string(quote) + rewritten + string(quote)
	})
}

// rewriteRef resolves ref against the directory of file and returns its hashed
// form, preserving the reference's directory prefix so relative module
// specifiers ("../format.js") stay relative.
func (m *Manifest) rewriteRef(file, ref string) (string, bool) {
	if ref == "" || strings.ContainsAny(ref, "?#") {
		return "", false
	}

	var logical string
	switch {
	case strings.HasPrefix(ref, "/"):
		logical = strings.TrimPrefix(ref, "/")
	case strings.HasPrefix(ref, "./"), strings.HasPrefix(ref, "../"):
		logical = path.Clean(path.Join(path.Dir(file), ref))
	default:
		return "", false
	}

	hashed, ok := m.Hashed(logical)
	if !ok {
		return "", false
	}

	// Every local reference accepted above contains a slash, so i is >= 0.
	i := strings.LastIndex(ref, "/")
	return ref[:i+1] + path.Base(hashed), true
}
