package db_test

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"resumetitan/internal/db"
	"resumetitan/internal/db/dbtest"
)

func openTemp(t *testing.T) *db.DB {
	t.Helper()
	d, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func TestOpenCreatesParentDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "dir", "test.db")
	d, err := db.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })

	if d.Path() != path {
		t.Errorf("Path() = %q, want %q", d.Path(), path)
	}
}

func TestOpenAppliesPragmas(t *testing.T) {
	d := openTemp(t)
	ctx := context.Background()

	var journalMode string
	if err := d.Reader().QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatalf("journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Errorf("journal_mode = %q, want wal", journalMode)
	}

	var foreignKeys int
	if err := d.Reader().QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		t.Fatalf("foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Errorf("foreign_keys = %d, want 1", foreignKeys)
	}

	var busyTimeout int
	if err := d.Reader().QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busyTimeout); err != nil {
		t.Fatalf("busy_timeout: %v", err)
	}
	if busyTimeout != 5000 {
		t.Errorf("busy_timeout = %d, want 5000", busyTimeout)
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	d := openTemp(t)
	ctx := context.Background()

	if err := d.Migrate(ctx); err != nil {
		t.Fatalf("first Migrate: %v", err)
	}
	if err := d.Migrate(ctx); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}

	var count int
	if err := d.Reader().QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&count); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if count != 1 {
		t.Errorf("schema_migrations count = %d, want 1", count)
	}

	for _, table := range []string{"users", "sessions", "email_tokens", "usage", "resumes"} {
		var name string
		err := d.Reader().QueryRowContext(ctx,
			"SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?", table,
		).Scan(&name)
		if err != nil {
			t.Errorf("table %q: %v", table, err)
		}
	}
}

func TestMigrateSurvivesReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")

	first, err := db.Open(ctx, path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := first.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	second, err := db.Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() { _ = second.Close() })
	// Migrating an already-migrated database must be a no-op, not an error.
	if err := second.Migrate(ctx); err != nil {
		t.Fatalf("re-Migrate after reopen: %v", err)
	}
}

func TestForeignKeysEnforcedAndCascade(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()

	if _, err := d.Writer().ExecContext(ctx,
		"INSERT INTO resumes (user_id, data) VALUES (?, ?)", 999, `{}`,
	); err == nil {
		t.Error("inserting a resume for a missing user succeeded; want foreign key error")
	}

	res, err := d.Writer().ExecContext(ctx,
		"INSERT INTO users (email) VALUES (?)", "a@example.com",
	)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	userID, _ := res.LastInsertId()

	if _, err := d.Writer().ExecContext(ctx,
		"INSERT INTO resumes (user_id, data) VALUES (?, ?)", userID, `{}`,
	); err != nil {
		t.Fatalf("insert resume: %v", err)
	}

	if _, err := d.Writer().ExecContext(ctx, "DELETE FROM users WHERE id = ?", userID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	var remaining int
	if err := d.Reader().QueryRowContext(ctx,
		"SELECT COUNT(*) FROM resumes WHERE user_id = ?", userID,
	).Scan(&remaining); err != nil {
		t.Fatalf("count resumes: %v", err)
	}
	if remaining != 0 {
		t.Errorf("resumes after cascade = %d, want 0", remaining)
	}
}

func TestConcurrentReadAndWrite(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()

	var wg sync.WaitGroup
	errs := make(chan error, 64)

	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < 25; i++ {
				if _, err := d.Writer().ExecContext(ctx,
					"INSERT INTO users (email) VALUES (?)",
					"writer-"+string(rune('a'+w))+"-"+string(rune('a'+i%26))+".example.com",
				); err != nil {
					errs <- err
					return
				}
			}
		}(w)
	}

	for r := 0; r < 8; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				var count int
				if err := d.Reader().QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&count); err != nil {
					errs <- err
					return
				}
			}
		}()
	}

	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent access: %v", err)
	}
}
