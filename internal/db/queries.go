package db

import "resumetitan/internal/db/sqlcgen"

// ReaderQueries returns the generated queries bound to the read pool. Use it
// for reads that do not need to observe an in-flight write.
func (d *DB) ReaderQueries() *sqlcgen.Queries { return sqlcgen.New(d.reader) }

// WriterQueries returns the generated queries bound to the single write
// connection. Use it for writes, and for reads that must see the latest data.
func (d *DB) WriterQueries() *sqlcgen.Queries { return sqlcgen.New(d.writer) }
