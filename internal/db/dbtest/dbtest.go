// Package dbtest gives tests a fresh, migrated SQLite database that is closed
// and removed when the test ends. Each call uses its own temp directory, so
// tests can run in parallel without sharing state.
package dbtest

import (
	"context"
	"path/filepath"
	"testing"

	"resumetitan/internal/db"
)

// New opens a migrated database in a per-test temp directory and fails the
// test if anything goes wrong. The database is closed via t.Cleanup.
func New(t *testing.T) *db.DB {
	t.Helper()
	d, err := Open(t)
	if err != nil {
		t.Fatalf("dbtest.New: %v", err)
	}
	return d
}

// Open is like New but returns the error instead of failing the test.
func Open(t *testing.T) (*db.DB, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	d, err := db.Open(context.Background(), path)
	if err != nil {
		return nil, err
	}
	if err := d.Migrate(context.Background()); err != nil {
		_ = d.Close()
		return nil, err
	}
	t.Cleanup(func() { _ = d.Close() })
	return d, nil
}
