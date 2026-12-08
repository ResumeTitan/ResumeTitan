package db

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Backups are plain SQLite files produced by VACUUM INTO: a compacted,
// transactionally consistent copy of the database. The source database is not
// modified. Snapshots are named so they sort chronologically.
const (
	backupPrefix     = "resumetitan-"
	backupSuffix     = ".db"
	backupTimeLayout = "20060102T150405.000000000Z"
	backupTimeout    = 5 * time.Minute
)

// Backup writes a compacted snapshot of the database into dir and prunes old
// snapshots so that at most keep remain. It returns the path of the new
// snapshot. dir is created if it does not exist.
func (d *DB) Backup(ctx context.Context, dir string, keep int) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create backup directory %q: %w", dir, err)
	}

	dest := filepath.Join(dir, backupName(time.Now()))

	// VACUUM INTO cannot run inside a transaction and takes the write lock for
	// its duration, so bound it rather than let a slow disk stall startup.
	vctx, cancel := context.WithTimeout(ctx, backupTimeout)
	defer cancel()
	if _, err := d.writer.ExecContext(vctx, "VACUUM INTO ?", dest); err != nil {
		// Never leave a partial snapshot behind.
		_ = os.Remove(dest)
		return "", fmt.Errorf("vacuum into %q: %w", dest, err)
	}

	if err := pruneBackups(dir, keep); err != nil {
		return dest, fmt.Errorf("prune backups: %w", err)
	}
	return dest, nil
}

// backupName returns the snapshot file name for a moment in time.
func backupName(at time.Time) string {
	return backupPrefix + at.UTC().Format(backupTimeLayout) + backupSuffix
}

// pruneBackups deletes the oldest snapshots in dir, keeping the newest keep.
func pruneBackups(dir string, keep int) error {
	if keep < 1 {
		keep = 1
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read backup directory %q: %w", dir, err)
	}

	var snapshots []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, backupPrefix) || !strings.HasSuffix(name, backupSuffix) {
			continue
		}
		snapshots = append(snapshots, name)
	}
	if len(snapshots) <= keep {
		return nil
	}

	// Names sort chronologically, so the newest are at the end.
	sort.Strings(snapshots)
	for _, name := range snapshots[:len(snapshots)-keep] {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("remove old snapshot %q: %w", name, err)
		}
	}
	return nil
}
