package webassets

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

type Manifest struct {
	fsys    fs.FS
	hash    string
	logical map[string]string // css/base.css -> css/base.<hash>.css
	reverse map[string]string // css/base.<hash>.css -> css/base.css
	pages   map[string]struct{}
}

const hashLen = 10

// isHidden returns true if the file at path is hidden, false otherwise
func isHidden(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if strings.HasPrefix(seg, ".") {
			return true
		}
	}
	return false
}

// isPage returns true if the file at path is an HTML page, false otherwise
func isPage(p string) bool {
	return path.Dir(p) == "." && strings.HasSuffix(p, ".html")
}

func hashAssets(fsys fs.FS, assets []string) (string, error) {
	sorted := slices.Clone(assets)
	slices.Sort(sorted)

	h := sha256.New()
	for _, p := range sorted {
		content, err := fs.ReadFile(fsys, p)
		if err != nil {
			return "", fmt.Errorf("read asset %q: %w", p, err)
		}

		header := fmt.Sprintf("%d:%s:%d", len(p), p, len(content))
		_, _ = h.Write([]byte(header))
		_, _ = h.Write(content)
	}

	return hex.EncodeToString(h.Sum(nil))[:hashLen], nil
}

// hashedName replaces base file with extension and adds hash to the name
func hashedName(logical, hash string) string {
	ext := path.Ext(logical)
	return strings.TrimSuffix(logical, ext) + "." + hash + ext
}

// Build is main orchestrator, walk through files and update file names
// to include hashes.
func Build(fsys fs.FS) (*Manifest, error) {
	m := &Manifest{
		fsys:    fsys,
		logical: make(map[string]string),
		reverse: make(map[string]string),
		pages:   make(map[string]struct{}),
	}

	var assets []string
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || isHidden(path) {
			return nil
		}
		if isPage(path) {
			m.pages[path] = struct{}{}
			return nil
		}
		assets = append(assets, path)
		return nil
	})

	if err != nil {
		return nil, err
	}

	hash, err := hashAssets(fsys, assets)
	if err != nil {
		return nil, err
	}
	m.hash = hash

	for _, p := range assets {
		h := hashedName(p, hash)
		m.logical[p] = h
		m.reverse[h] = p
	}

	return m, nil
}

// Hash is a getter for manifest hash
func (m *Manifest) Hash() string {
	return m.hash
}

// IsPage returns true if the page name exists, false otherwise
func (m *Manifest) IsPage(p string) bool {
	_, ok := m.pages[p]
	return ok
}

// Hashes returns hashed path and true if the logical path exists
func (m *Manifest) Hashed(logical string) (string, bool) {
	h, ok := m.logical[logical]
	return h, ok
}

// Original returns logical path and true if the hashed path exists
func (m *Manifest) Original(hashed string) (string, bool) {
	p, ok := m.reverse[hashed]
	return p, ok
}
