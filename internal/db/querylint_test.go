package db_test

// This file is not a normal unit test: it is the ownership lint from E2.3. It
// scans internal/db/queries/*.sql and fails if a statement that touches a
// user-owned table is not scoped to the user. It runs as part of `go test`
// (and therefore CI), and is also exposed as `make lint-sql`.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// ownedByUserID tables belong to a user and are addressed by id. Every
// statement that mentions one must also filter by user_id.
var ownedByUserID = []string{"resumes", "cover_letters", "interviews"}

// ownedByTokenOrUser tables are reached either by a bearer token (token_hash)
// or by user_id; one of the two must be present.
var ownedByTokenOrUser = []string{"sessions", "email_tokens"}

// ownedByUser tables must always carry user_id.
var ownedByUser = []string{"usage"}

// notOwned tables hold rows that are not owned by another user.
var notOwned = map[string]bool{"users": true}

var (
	queryNameRe = regexp.MustCompile(`(?m)^--\s*name:\s*(\w+)\s+:\w+\s*$`)
	tableNameRe = regexp.MustCompile(`(?i)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?(\w+)`)
)

type namedQuery struct {
	name string
	sql  string
}

func TestQueriesAreOwnerScoped(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("queries", "*.sql"))
	if err != nil {
		t.Fatalf("glob queries: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no query files found under queries/")
	}

	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		for _, q := range splitNamedQueries(string(src)) {
			if err := checkOwnerScope(q.name, strings.ToLower(q.sql)); err != nil {
				t.Errorf("%s: %v", filepath.Base(file), err)
			}
		}
	}
}

func TestEveryTableIsClassified(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("migrations", "*.sql"))
	if err != nil {
		t.Fatalf("glob migrations: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no migration files found under migrations/")
	}

	known := map[string]bool{}
	for _, table := range ownedByUserID {
		known[table] = true
	}
	for _, table := range ownedByTokenOrUser {
		known[table] = true
	}
	for _, table := range ownedByUser {
		known[table] = true
	}
	for table := range notOwned {
		known[table] = true
	}

	found := map[string]bool{}
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		for _, match := range tableNameRe.FindAllStringSubmatch(string(src), -1) {
			found[match[1]] = true
		}
	}
	if len(found) == 0 {
		t.Fatal("no tables found in migrations/")
	}

	tables := make([]string, 0, len(found))
	for table := range found {
		tables = append(tables, table)
	}
	sort.Strings(tables)
	for _, table := range tables {
		if !known[table] {
			t.Errorf("table %q is not classified in querylint_test.go; add it to the owned or not-owned lists", table)
		}
	}
}

func splitNamedQueries(src string) []namedQuery {
	idx := queryNameRe.FindAllStringSubmatchIndex(src, -1)
	out := make([]namedQuery, 0, len(idx))
	for i, m := range idx {
		start := m[1]
		end := len(src)
		if i+1 < len(idx) {
			end = idx[i+1][0]
		}
		out = append(out, namedQuery{name: src[m[2]:m[3]], sql: src[start:end]})
	}
	return out
}

func checkOwnerScope(name, sql string) error {
	// A statement may opt out of the ownership rule when it is genuinely
	// global maintenance, e.g. deleting expired sessions for every user.
	if strings.Contains(sql, "owner-scope: global") {
		return nil
	}

	hasUserID := containsWord(sql, "user_id")
	hasTokenHash := containsWord(sql, "token_hash")

	for _, table := range ownedByUserID {
		if containsWord(sql, table) && !hasUserID {
			return fmt.Errorf("query %q touches %s without user_id", name, table)
		}
	}
	for _, table := range ownedByTokenOrUser {
		if containsWord(sql, table) && !hasUserID && !hasTokenHash {
			return fmt.Errorf("query %q touches %s without user_id or token_hash", name, table)
		}
	}
	for _, table := range ownedByUser {
		if containsWord(sql, table) && !hasUserID {
			return fmt.Errorf("query %q touches %s without user_id", name, table)
		}
	}
	return nil
}

func containsWord(s, word string) bool {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(word) + `\b`).MatchString(s)
}
