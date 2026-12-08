package db_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"resumetitan/internal/db"
	"resumetitan/internal/db/dbtest"
	"resumetitan/internal/db/sqlcgen"
)

func TestBackupWritesSnapshot(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dir := filepath.Join(t.TempDir(), "backups")

	path, err := d.Backup(ctx, dir, 7)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat snapshot: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("snapshot is empty")
	}
	if !strings.Contains(filepath.Base(path), "resumetitan-") {
		t.Errorf("snapshot name %q does not look like ours", filepath.Base(path))
	}

	assertIntegrityOK(t, path)
}

func TestBackupPrunesOldSnapshots(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	dir := filepath.Join(t.TempDir(), "backups")

	var paths []string
	for i := 0; i < 4; i++ {
		path, err := d.Backup(ctx, dir, 2)
		if err != nil {
			t.Fatalf("Backup %d: %v", i, err)
		}
		paths = append(paths, path)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("snapshot count = %d, want 2", len(entries))
	}

	// The two newest survive; the two oldest are pruned.
	for i, path := range paths {
		_, err := os.Stat(path)
		gone := os.IsNotExist(err)
		if i < 2 && !gone {
			t.Errorf("old snapshot %d still present", i)
		}
		if i >= 2 && gone {
			t.Errorf("new snapshot %d was pruned", i)
		}
	}
}

// TestBackupAndRestore is the documented restore, run for real: insert data,
// snapshot it, then open the snapshot as a database and read the data back.
func TestBackupAndRestore(t *testing.T) {
	ctx := context.Background()
	src := dbtest.New(t)
	dir := filepath.Join(t.TempDir(), "backups")

	name := "Grace Hopper"
	user, err := src.WriterQueries().CreateUser(ctx, sqlcgen.CreateUserParams{
		Email: "grace@example.com",
		Name:  &name,
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	resume, err := src.WriterQueries().CreateResume(ctx, sqlcgen.CreateResumeParams{
		UserID: user.ID,
		Name:   "Resume",
		Theme:  "professional",
		Font:   "times-new-roman",
		Data:   `{"basics":{"name":"Grace Hopper"}}`,
	})
	if err != nil {
		t.Fatalf("CreateResume: %v", err)
	}

	snapshot, err := src.Backup(ctx, dir, 7)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}

	restored, err := db.Open(ctx, snapshot)
	if err != nil {
		t.Fatalf("open snapshot: %v", err)
	}
	t.Cleanup(func() { _ = restored.Close() })

	got, err := restored.ReaderQueries().GetResume(ctx, sqlcgen.GetResumeParams{
		ID:     resume.ID,
		UserID: user.ID,
	})
	if err != nil {
		t.Fatalf("read resume from snapshot: %v", err)
	}
	if got.Data != resume.Data {
		t.Errorf("restored data = %q, want %q", got.Data, resume.Data)
	}
}

func assertIntegrityOK(t *testing.T, path string) {
	t.Helper()
	d, err := db.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open snapshot: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })

	var result string
	if err := d.Reader().QueryRowContext(context.Background(), "PRAGMA integrity_check").Scan(&result); err != nil {
		t.Fatalf("integrity_check: %v", err)
	}
	if result != "ok" {
		t.Errorf("integrity_check = %q, want ok", result)
	}
}
