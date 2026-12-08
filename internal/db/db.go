// Package db owns the SQLite connection, its pragmas and the schema
// migrations. One file holds everything.
//
// SQLite allows a single writer at a time, so the write pool is capped at one
// connection while reads use a small pool. WAL mode lets those readers proceed
// while a write is in flight.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// readerPoolSize is the number of concurrent read connections.
const readerPoolSize = 4

// DB is a handle to one SQLite file: a one-connection write pool and a small
// read pool over the same file.
type DB struct {
	writer *sql.DB
	reader *sql.DB
	path   string
}

// Open opens (creating it and its parent directory if needed) the SQLite
// database at path and applies the pragmas the app relies on. Callers must
// call Close when done. Migrations are not run here; call Migrate.
func Open(ctx context.Context, path string) (*DB, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create database directory %q: %w", dir, err)
		}
	}

	dsn := dsn(path)

	writer, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open write pool: %w", err)
	}
	writer.SetMaxOpenConns(1)
	writer.SetMaxIdleConns(1)
	writer.SetConnMaxLifetime(0)

	reader, err := sql.Open("sqlite", dsn)
	if err != nil {
		_ = writer.Close()
		return nil, fmt.Errorf("open read pool: %w", err)
	}
	reader.SetMaxOpenConns(readerPoolSize)
	reader.SetMaxIdleConns(readerPoolSize)
	reader.SetConnMaxLifetime(0)

	d := &DB{writer: writer, reader: reader, path: path}
	if err := d.checkPragmas(ctx); err != nil {
		_ = d.Close()
		return nil, err
	}
	return d, nil
}

// dsn builds the modernc.org/sqlite connection string. Pragmas are applied on
// every new connection in both pools.
func dsn(path string) string {
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(ON)")
	q.Add("_pragma", "synchronous(NORMAL)")
	return "file:" + path + "?" + q.Encode()
}

// checkPragmas confirms the settings the app depends on actually took effect.
func (d *DB) checkPragmas(ctx context.Context) error {
	var journalMode string
	if err := d.writer.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil {
		return fmt.Errorf("read journal_mode: %w", err)
	}
	if journalMode != "wal" {
		return fmt.Errorf("journal_mode = %q, want wal", journalMode)
	}

	var foreignKeys int
	if err := d.writer.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		return fmt.Errorf("read foreign_keys: %w", err)
	}
	if foreignKeys != 1 {
		return fmt.Errorf("foreign_keys = %d, want 1", foreignKeys)
	}
	return nil
}

// Writer returns the write pool. It holds a single connection, so writes are
// serialized by SQLite anyway.
func (d *DB) Writer() *sql.DB { return d.writer }

// Reader returns the read pool.
func (d *DB) Reader() *sql.DB { return d.reader }

// Path is the filesystem path of the database file.
func (d *DB) Path() string { return d.path }

// Ping checks that the database is reachable, for the health endpoint.
func (d *DB) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return d.reader.PingContext(ctx)
}

// Close closes both pools.
func (d *DB) Close() error {
	err := d.writer.Close()
	if rerr := d.reader.Close(); err == nil {
		err = rerr
	}
	return err
}
